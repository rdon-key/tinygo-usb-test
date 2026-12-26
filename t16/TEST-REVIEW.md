# T16 試験コードの静的レビュー

対象は `README.md`、`pc/main.go`、`pc/trial.go`、`pc/usb_linux.go`、`pico/main.go`。既存の `REPORT.md`、`REVIEW.md`、`IMPLEMENTATION.md` と結果 CSV を照合した。実装の参照先は TinyGo 0.44.0 に関する既存解析と、`019d456185ba701871ec2015ed868f3559ebfe3d` を起点とする `fix/rp2040-usb-bus-reset` の現作業差分。今回の判定は静的レビューに基づく。実機試験とビルドは実施していない。

現行 T16 は、同じポートで再構成後に記述子、標準・CDC 制御要求、16 バイトの双方向エコーが通ったことと、ファームウェアがアドレス 0 として記録した内部状態を確認できる。ISR 完了時点の保証、EP0 継続状態の破棄、USB 上の DATA0、EP0 の生ビットとバス上の応答の対応は別の証拠が必要。後続のビルド確認済み差分には、このレビューから実機結果を帰属させない。

## 1. cores の実行コアとスナップショットの競合

`runtime/runtime_rp2.go:281–285` の RP2 起動経路では、core 0 が `initStdio` から `machine.InitSerial` を呼ぶ。USB serial の `Configure` が呼び出し側の NVIC に USB IRQ を有効化する。`runtime/scheduler_cores.go:64–101` はその後に二次コアを起動し、アプリケーションの main を未固定の goroutine として開始する。`pico/main.go:100–106,113–130` の `interrupt.Disable` は実行中のコアだけをマスクする。`tasks` の単一コアでは main と USB IRQ によるソフトウェア更新は直列化できる。`cores` では main の core 0 実行を現行コードから保証できない。

`pico/main.go:39–42,49–98,113–130` で、SETUP IRQ は `armedUntil` と `before` を更新し、`afterReset` をクリア・返送する。main はその同じ変数を読み書きする。別コアでは arm、初期化、採取、読み出しが重なり、複数ワードの時刻、スナップショットの内容、TinyGo 内部フィールドに競合が生じる。`snapshot` は先頭で magic を書き、`pc/trial.go:151–157` は magic で有効性を判断するため、作成途中でも有効として読める。`volatile` は MMIO アクセス用で、コア間同期や複数レジスタの同時採取を提供しない。core 0 でも USB コントローラは IRQ をマスクした間に動作する。 [Go Memory Model](https://go.dev/ref/mem)

改善時は、現行 RP2 実装の初期化経路を確認した対象で `machine.AssignCore(0)` を main の最初に実行し、診断ハンドラ登録、採取、arm 管理を IRQ 所有コアに寄せる。USB が既に接続されてから登録する現行手順についても、診断の有効化と列挙を順序付け、期待ファームウェアへの preflight が成立した試行だけを使う。採取は必要な読み出しだけを短い IRQ マスク区間に置き、整形と検証は区間外で行う。別コアの CDC 利用を意図的に試す場合はシナリオを分け、計測側が所有する完成済みデータを同期して発行する。atomic な ready フラグで公開を整えても、別コアやハードウェアが更新する TinyGo 内部値まで一貫する保証は得られない。IRQ からブロックする同期は避ける。

## 2. アドレス 0 と Bus Reset 完了の区別

`pico/main.go:118–126` の採取条件は、arm 時に記録したアドレスが非 0 で、ポーリング時に `ADDR_ENDP` のアドレスが 0 であること。`snapshot` は途中でもう一度アドレスを読む。core 0 固定なら走行中の USB ISR に main が割り込むことはないが、アドレス値自体は IRQ 要因や ISR の復帰を示さない。現 RP2 差分でもアドレス 0 の書き込み後に EP0 の処理が続くため、別コアからは途中を読める。短いアドレス 0 の区間をポーリングで見逃すこともある。`pc/trial.go:216–228` の `default address != 0` は同じアドレス検出を前提にした検査で、独立したリセット完了証拠にならない。

`pc/usb_linux.go:100–105` の `libusb_reset_device` はポートリセット後に OS が構成と alternate setting の復元を試みる。戻った後の制御転送は、それ以前の Default 状態を直接検査できない。USB 2.0 §9.4.2 でも Default 状態の `GET_CONFIGURATION` の動作は未規定。 [libusb Device handling](https://libusb.sourceforge.io/api-1.0/group__libusb__dev.html) · [USB 2.0 Specification](https://www.usb.org/document-library/usb-20-specification)

改善後のフェーズ名は `before`、`address-zero sample`、`reconfigured` とし、ホストのリセット要求と結果、試行 ID、採取順序を関連付ける。バスキャプチャは物理リセットと最初の SETUP の順序を確認できる。ISR 終了を必須の主張にする場合は、終了点と同期した診断マーカー等が利用できる計測環境で別に確認する。その証拠が得られない環境ではアドレス 0 の観測値として報告し、ISR 完了条件を未確認とする。

## 3. 計測が USB に与える影響

`pico/main.go:49–98,113–139` では、arm とスナップショット取得が USB IRQ 内の処理時間を増やす。main も IRQ を止めて複数のレジスタとソフトウェア変数を採取する。`100 µs` の sleep は実際の採取周期や上限を保証しない。5 秒の窓にはホストによる事前スナップショットの読み出しと非対応要求も含まれ、判定の `now` は IRQ マスクより前に取得する。LED と CDC エコーも同じループで動く。`pc/trial.go:190–210` の arm 応答、読み出し、意図的な STALL は、それぞれ EP0 の転送やバッファ状態を変える。`before` スナップショットは意図的な STALL より前なので、そのリセット直前の生ビットは同じスナップショットから確定できない。

採取は試行ごとに一度とし、同じ arm にひも付く timestamp・採取フェーズと有効性を記録する。窓の始点と arm からリセット要求までの経過を記録し、所定の窓に収まらない場合は観測不能として扱う。通常のリセット・復旧経路と、意図的に EP0 を STALL させる経路は分ける。タイミングが判定対象になる場合は、計測を入れた構成を明記し、USB バスキャプチャなど低干渉の観測で発生順序を照合する。

## 4. EP0 継続送信の検証範囲

`pico/main.go:25–30,68,83–94` は外部シンボルの特定レイアウトを前提に `offset` だけを 16 ビットで記録する。`data == nil` は未観測。`pc/trial.go:62–78,170–210,216–228` は 64 バイト超の構成記述子を同期要求で読み切ってから reset する。診断の応答自体は 40 バイト。非対応要求での STALL も継続データが保留されたことを示さない。既存 CSV のリセット前・アドレス 0・再構成後の `offset` はいずれも 0。従って現行試験で確認できるのは採取時の `offset == 0` と、後続の EP0 要求の成功まで。Bus Reset と新規 SETUP それぞれの破棄経路や、旧 IN データの再送防止は未検証。

追加検証は独立したシナリオで、識別可能な複数パケット応答を開始し、実際に継続が pending だと確認した上で、完了前に Bus Reset または別の SETUP を送る。両パターンについて `offset` と `data` の破棄、および新規要求の応答に旧データが出ないことを個別に確認する。ホストが途中で次のトークンを制御できることとバス上の順序の証拠が必要で、同期 libusb 要求の戻りだけではその窓を保証できない。pending を作れなかった試行はこの項目を `NOT_TESTED` とする。 [USB 2.0 §8.5.3](https://www.usb.org/document-library/usb-20-specification)

## 5. 論理状態と非 EP0 の観測・判定

| 項目 | 現行の証拠と限界 | 改善後の判定条件 |
| --- | --- | --- |
| Configuration、準備フラグ | `pico/main.go:53–56` の内部値、再構成後の `GET_CONFIGURATION == 1`。後者は Linux の復元後。 | 旧構成が 1・準備済みの同じ試行で、妥当なアドレス 0 標本の構成 0・準備 false を別々に判定。再構成後の構成 1・準備 true も独立して記録。 |
| Interface | alternate setting を読まず、現行 CDC fixture で alt 0 以外を使っていない。 | 非 0 の有効な alternate を持つ専用 fixture で設定と旧値を確認。Default でインターフェース要求を送らず、対象内部値または構成 1 を選んだ直後かつホストが旧 alternate を復元する前の状態を確認。restore 後しか読めない場合は未検証。 |
| Remote Wakeup | 現行構成記述子の `bmAttributes = 0xa0` は能力を広告する。ホストは enable を操作せず、probe に読み出しもない。 | 広告した構成に対して合法に `SET_FEATURE(DEVICE_REMOTE_WAKEUP)` を送り、enable が立ったこととリセットで解除されたことを検証する。デバイス `GET_STATUS` の bit 1 は実装が妥当な場合に使用し、既知の `GET_STATUS` 不備があるビルドでは検証済み内部値等を用いる。実際のリモートウェイク信号は別項目。 |
| 非 EP0 の Enable とバッファ | `pico/main.go:64–67`、`pc/trial.go:137–149,216–240` は CDC の `0x81`・`0x82`・`0x02` の Enable を検査し、bulk IN/OUT のバッファ制御語を記録する。 | 記述子で旧構成のエンドポイントを特定し、全対象方向の旧 Enable が落ち、再構成後に対象方向が復帰することを確認。コントローラ全体への主張には全対応方向の証拠が必要。RP2 の無効化済み DPRAM の残値は記録し、所有権が移った時点と再アーム時の設定を区別する。全制御語ゼロを一律に要求しない。 |
| PID と旧転送 | bulk バッファの生値から PID ビットは抽出可能。ソフトウェアの次回 PID、ワイヤ上の DATA PID、旧完了の破棄、通知 EP の転送は未確認。 | 方向ごとに旧トグルが既定値と異なることを成立させ、構成選択直後の最初の有効なデータトランザクションをバス上で確認。内部 PID とバッファ語は再アーム前後を区別して補助証拠にする。未実行の方向は未検証。旧パケットは新規 nonce 付きエコーとの取り違えを検出できるようにする。 |
| Halt と CDC | `pc/trial.go:186–195,239–246` の `SET_FEATURE` と `GET_STATUS` は論理状態を見ており、`0x82` が転送に STALL を返した証拠はない。DTR/RTS と CDC RX 残量は補助観測。再構成後のエコーはライン設定後に実行する。 | 論理 Halt クリア、標準要求の bit、実際の対象 EP の STALL／復旧を独立判定。Halt 設定に対応する fixture では対象パイプに有効なトークンを送り、STALL を確認する。再構成後はクラス再設定の有無を明記し、設定後の復旧を確認する。DTR/RTS、初期ボーレート、RX 残量は検証するライフサイクル仕様や期待値を定義した場合に判定へ入れる。 |

USB 2.0 §9.1.1.3、§9.1.1.5、§9.4.5、§9.4.7、§9.4.9 を適用する。特に bulk/interrupt の Halt 対応と、`SET_FEATURE(ENDPOINT_HALT)` で明示的に設定する任意の対応は区別する。RP2040 のバッファ語の `AVAILABLE`、`FULL`、PID はハードウェアとの共有状態なので、単一のソフトウェア読み出しだけからバス上の PID や所有権移転の時点を断定しない。 [USB 2.0 Specification](https://www.usb.org/document-library/usb-20-specification) · [RP2040 datasheet §4.1.2.7–8](https://datasheets.raspberrypi.com/rp2040/rp2040-datasheet.pdf)

## 6. EP0 の STALL 生ビットと USB 応答

`pc/trial.go:201–212` の非対応要求による libusb `PIPE` は、その制御要求に対するプロトコル STALL の証拠。`pc/trial.go:227–228` の `0x800` 検査は EP0 IN/OUT バッファ制御ワードの STALL ビットだけを見ており、RP2040 の `EP_STALL_ARM`、次の SETUP、実際のハンドシェイクは調べない。RP2040 の制御 EP では `EP_STALL_ARM` が STALL の有効性に関与し、新規 SETUP で解除される。USB 2.0 の protocol STALL は次の SETUP で回復する動作を求める。既存ログには生ビット残留と再構成後の正当な EP0 要求成功が同時に記録されている。 [RP2040 datasheet §4.1.4 `EP_STALL_ARM`](https://datasheets.raspberrypi.com/rp2040/rp2040-datasheet.pdf) · [USB 2.0 §8.5.3.4](https://www.usb.org/document-library/usb-20-specification)

`ep0_buffer_stall` を診断値として保持する。機能判定は、新しい正当な制御要求の応答内容と完了に基づく。最初の post-reset SETUP を判定する場合は列挙中のバス記録を採る。現行の post-reset ホスト要求は OS が列挙・復元した後の動作しか証明しない。生ビット単独で USB 仕様 FAIL を出す現行条件は、実装固有のレジスタ初期化要件がある場合の独立項目に変更する。

## 7. 結果分類と中断

`pc/trial.go:23–41` は FAIL が他の分類を上書きし、libusb の TIMEOUT 以外の転送エラーを一律 FAIL にする。`execute` のリセット失敗後も同じハンドルで取得を続ける。権限・claim 失敗、対象違い、計測データ不正、`NO_DEVICE`、`NOT_FOUND`、意図しない `PIPE` から、同じ DUT の仕様不一致を一律には導けない。`pc/main.go:71–128` は実行後の context 状態で試行結果を ABORTED に差し替えることがあり、未刺激のエラーも完了数に含め、FAIL と運用上のエラーを一つの失敗率にまとめる。USB control と bulk に設定した 1.5 秒は `libusb_reset_device` 自体に適用されず、同期呼び出し中の中断は即時に反映されない。 [libusb Device handling](https://libusb.sourceforge.io/api-1.0/group__libusb__dev.html) · [libusb synchronous I/O](https://libusb.sourceforge.io/api-1.0/group__libusb__syncio.html)

| 結果 | 記録条件 |
| --- | --- |
| PASS | 同一試行・対象で、定義した必須項目すべてに有効な観測があり、期待値に一致。別項目の未試験をこの PASS で代用しない。 |
| FAIL | 有効な刺激、対象同一性、観測条件が成立した項目で仕様または fixture の明示要件と不一致。どの要件かを記録する。 |
| TIMEOUT | 有効な刺激の後、観測手段が成立したフェーズで期限までに所定の事象が現れない。転送段階、実測時間、部分受信データを保持する。 |
| ERROR | preflight、権限、ハンドル、計測形式、対象同一性などの不備により判定不能。ポーリングによる標本の取り逃しも、DUT の応答期限違反の証拠がなければ判定不能。 |
| ABORTED | 中断が進行中の試行の完了を妨げた。既に確定した試行と、中断までに得た部分証拠を保持。 |
| NOT_TESTED | 項目単位で必要な刺激や観測を実施できなかった場合。必須項目に残れば試行を PASS にしない。 |

結果はフェーズと根拠を保存した上で集約し、開始・リセット要求済み・結果確定の数を分ける。`NOT_FOUND` で旧ハンドルが無効になった場合は物理ポートと診断 ID が一致する対象を期限内に再取得し、旧ハンドルのエラーと復旧経過を保持する。付随する `NO_DEVICE` などは発生段階とポート観測から判定する。同期 reset の中断境界は明示し、厳密な全体期限が必要ならハンドルを単一の所有者に限定したヘルパープロセス等を検討する。時間切れ後のデバイス状態を再確認するまで次の試行を開始しない。

## 8. RP2040、RP2350、RA4M1 の対応範囲

現行 firmware は `pico/main.go:1,17–47,52–68,108–110` が `rp2040 && serial.usb`、RP2040 のレジスタ名と DPRAM、TinyGo 内部シンボル、GP28 に依存する。RP2350 は RP2 の論理プローブを流用できるが、USB MMIO の定義、対応する DPRAM の配置とレジスタの意味、USB IRQ の所有コア、対象ボードのピンは別途照合する。RA4M1 は USBFS の Default/DVSQ、DCP と各 pipe に合わせた薄いアダプタを設け、RP2 の DPRAM ビットを模倣しない。RA4M1 の pipe `PID` の NAK/BUF/STALL と USB の DATA0/DATA1 用シーケンス状態を別々に扱う。core 0 に固定する RP2 固有の話を RA4M1 の試験要件に持ち込まない。 [RP2350 datasheet §12.7](https://datasheets.raspberrypi.com/rp2350/rp2350-datasheet.pdf) · [RA4M1 Hardware User's Manual, USBFS](https://files.waveshare.com/wiki/RA4M1-Zero/Reference_manual-ra4m1.pdf)

ホスト側は現行の discovery、port reset、標準・CDC 要求、エコー、CSV を一つの流れで使用する。記述子を検証して interface 番号、endpoint アドレス、方向、型をマッピングする。version と capability を持つ共通の診断形式に論理状態と採取フェーズを載せ、レジスタ語はターゲット固有の補助欄にする。対応しない指標をゼロ値に置換せず、`NOT_TESTED` と記録する。今回のレビューでは追加ターゲットをビルド・試験していない。

## 9. 偽 PASS、偽 FAIL、試行間の状態

- **偽 PASS**。magic のみで通る途中・取り違えのスナップショット、最初から 0 の EP0 `offset`、論理 `GET_STATUS` だけでの物理 Halt 判定、VID/PID が同じ別ビルド、以前の試行と同一の 16 バイトエコー。`pc/trial.go:62–78,110–167` のエコーはフェーズと試行番号だけなので、別実行の同番号で再利用される。
- **偽 FAIL**。EP0 の生 STALL ビットだけで失敗、権限・USB ハンドル消失を DUT の FAIL に集計、取り逃したアドレス 0 や部分受信の誤分類。前回の CDC バイトや未完了転送が残っている場合、固有の応答と区別せず現試行の不一致にできる。
- **試行の隔離**。`pc/usb_linux.go:33–98` の物理ポート照合と interface の claim/release は保持する。`pc/main.go:71–97` の繰り返しは、ファームウェアの再起動や FIFO の空状態を保証しない。claim/release 時のドライバの再バインドや CDC ライン制御の変化も記録する。arm と各採取に起動セッション ID および一意の試行 ID を付け、echo に試行 ID とフェーズを含める。旧データの混入は刺激前の quiescence を期限付きで点検し、検出した残留を記録する。リセット中・直後にデータを無条件で捨てて旧転送を隠したり、追加リセットで試行を置き換えたりしない。

まず単発を基準にし、再現条件として物理ポート、OS と libusb、ドライバの claim 状態、採取窓、明示的な scheduler、各フェーズの elapsed を残す。`pc/main.go` の排他的 CSV 作成と行ごとの flush は保持し、出力失敗を試験対象の不一致とは分ける。既存 CSV と `REPORT.md` の判定は当時の試験定義とともに保存する。

## 10. ファームウェアと試行結果の識別

`README.md` のビルド例には `-scheduler` の明示がなく、`pc/main.go:30–66` と `pc/trial.go:170–180` の出力からコンパイラやファームウェアの作業差分を識別できない。`pico/main.go:17–30` の `go:extern` はシンボル名とレイアウトに依存するため、利用する TinyGo ビルドを特定できることは計測条件でもある。

ビルド時に試験ソースの revision と内容ハッシュ、TinyGo ソースのコミットと使用した作業差分のハッシュ、実行した `tinygo version` の出力、明示した `-target`・`-scheduler`・`-serial`、診断 schema を manifest に記録する。未追跡の T16 ソースや `TINYGOROOT` を別途指定したビルドも、HEAD やコンパイラの表示バージョンだけで同一とみなさない。manifest から得た build ID を firmware の診断応答に載せ、最終 UF2/BIN の SHA-256 は同じ ID をキーにしたビルド記録へ保存する。ホストは arm 前と復旧後に build ID・起動セッション・capability を読み、全試行の結果に転記する。ID が取れないビルドを期待ビルドと関連付けられない場合は、新しい試験定義で PASS にしない。

## 改善の実施順序

1. RP2040 `tasks` を基準に、採取フェーズ名、妥当性条件、項目別の判定と試行 ID／build ID を定義する。CDC 通信、EP0 応答、レジスタ状態を独立した項目にする。
2. RP2 の `cores` で採取と IRQ の所有コアを一致させ、採取完了の公開とホスト側の対象再確認を揃える。コア間 CDC 競合の試行は別シナリオとして扱う。
3. 実際に pending な EP0、非 0 alternate、enable 済み Remote Wakeup、初期値と異なるトグルを成立させられる場合に専用シナリオを追加する。同一ホストプロトコルの capability で RP2350 と RA4M1 の観測を選ぶ。

## 追記 — T17〜T19 廃止と T20 の静的レビュー

この節は統合前のレビュー記録。T17〜T19 専用の vendor 診断要求、追加スロット、EP0 継続内部値の読み出し、ホストの長応答試験とトレース判定、そのテスト、ビルド指定と専用 README を削除した。当時は T20 を独立試験として残していた。統合後のレビューは末尾を参照。

### T20 が現在観測する順序

1. ホストは通常のエコーと CDC 設定を確認して arm する。診断要求で core 1 の writer を有効にし、同じ nonce の 16 バイトを bulk IN で受信した後に、同期ポートリセットを呼ぶ。その後の復旧確認はクラス要求と新しいエコーによる。 [ホスト試行](pc/trial.go)
2. RP2 cores の main は `AssignCore(0)`、writer goroutine は `AssignCore(1)` を割り込み有効時に一度呼ぶ。USB IRQ は core 0 のシリアル初期化時に有効になる。core 1 は 500 ms の投入窓で Write の直前に `workerActive` に ticket を書き、直後に 0 に戻す。 [試験ファームウェア](pico/cores.go) · [採取と class callback](pico/main.go)
3. RP2 の Bus Reset は class stop を呼んだ後に論理状態を初期化し、非 EP0 を無効化する。クラス停止では CDC の stop callback が先に lifecycle lock 下で停止・転送管理を更新し、その後に試験用 callback がマーカーを読む。試験用 callback は `workerActive != 0` を記録して次の投入を停止する。 `Default` 標本はこの記録を保存するが、アドレス 0 採取は独立した ISR 終了証拠にはならない。

### 所見と判定への影響

| 観点 | コード上の根拠と結論 |
| --- | --- |
| コア間同期と可視性 | USB IRQ とスナップショットを core 0 に寄せているため、採取側のローカル IRQ マスクで通常の probe 状態を直列化できる。要求、nonce の各 32-bit ワード、進行マーカーは atomic。要求 ticket の発行前に nonce を書くので、置換がない限り writer がその値を読める。ただし複数の atomic をまとめた一括読取りではなく、要求の置換が重なると nonce の両半分が別世代になる可能性がある。callback の `workerActive != 0` も現試行との ticket 一致を見ない。ホストの最初のエコー検査と単一ホスト運用は通常経路の取り違えを抑えるが、別実行や複数の診断要求が競合する場合を排除しない。 |
| Write と Bus Reset の競合 | CDC の `txLock` は通常 goroutine の送信 producer を直列化する。lifecycle lock は `running`、inflight と TX pump の操作を直列化する。Write は ring への投入と `kickTx` を行い、停止済みなら `kickTx` が EP を再アームしない。停止前の投入、停止後の ring 追加、再構成後の pump 再開は別の現象。CDC の stop は TX/RX ring を保持するので、再構成後の旧 CDC フレームだけでは、旧 USB 転送が復活したと判断できない。 `lineState` は SETUP IRQ と Write が共有する通常フィールドで、この試験の atomic マーカーの同期範囲外。CDC の既存の実装上の論点であり、今回の試験廃止で生じた差分ではない。 |
| Write 区間の証明範囲 | 現行 bit は「ある Write 呼出しの直前から直後までの区間に、試験用 stop callback が入った」証拠。API に入る直前や戻った直後の短い区間、txLock 待ち、ring 空き待ちも含め得る。USB 上でデータを送信中、内部ロック保持中、DPRAM 書込み中を示さない。callback は CDC の実際の停止処理より後なので、その停止処理と重なった Write を取り逃すこともある。また同じ callback は通常の構成変更でも呼ばれ、arm 中の複数回の値を OR するため、マーカー単独ではどの停止イベントかを特定できない。 |
| デッドロックとタイムアウト | マーカーの読取りと停止要求は atomic で、IRQ が writer 終了や txLock を待つ構造はない。参照 TinyGo の CDC stop は lifecycle lock を取得するが、Write の ring 空き待ちはこの lock の外で、静的に直ちにロック循環を示す経路は見つからない。ただし、ホストは最初の IN 一件を受け取った後に IN を読まない。ring が満杯になり CDC Write が継続して空きを待つと、500 ms は次の Write の投入期限にすぎず、その Write を中断できない。停止は ring を消去せず、core 0 のエコーも txLock 待ちになり得る。ホストの control/bulk 1.5 秒と再取得用の期限は同期 `libusb_reset_device` の期限を保証しない。復旧タイムアウトだけでは USB 回復不能、ring の背圧、制御応答停止を区別できない。 |
| 偽 PASS | 基準 IN の nonce 一致はリセット前に通信した証拠。短い Write が既に終了し、次の Write がまだ始まっていない場合、リセットとの重なりは示さない。別イベントのマーカーや別 ticket を誤帰属すると現試行の競合を過大評価できる。現行の PASS が主張できる範囲は、正しく対応付けられた API 区間・class stop とその後の復旧まで。 |
| 偽 FAIL と未観測 | 旧 worker フレームが、仕様どおり保持された ring から再送されると、現行エコーは先頭 16 バイトの不一致を直ちに FAIL とする。本来のエコーはその後に届く可能性がある。別の観測として旧フレームを保存し、期待エコーを期限内に探す必要がある。短い API 呼出しとポートリセットの遅延のため、重なりが成立しない場合は NOT_TESTED。Default 標本がなく観測系を検証できない場合は ERROR。 |
| 現在の設備 | 既存の Raspberry Pi Linux ホストと接続されている RP2040 で、ポートリセット要求、nonce 付き CDC transfer、ファームウェアの class stop 時のマーカー、再構成後の通信は取得可能。RP2350 は cores ビルド対象だが、このレビューでは接続を確認していない。Linux の USB ログや usbmon を利用できる環境ならホスト側 URB の補助証拠を取得できる。URB と API マーカーだけでは USB 上のトークンと MCU 内部の停止・バッファ書込みの精密な前後関係は確定できない。そこまで必要なら、同期したバスキャプチャと MCU 側トレースが必要。今回、実機やポートを操作していない。 |

TinyGo 側の主な参照箇所は `src/runtime/runtime_rp2.go` の serial 初期化と `src/runtime/scheduler_cores.go` の二次コア起動、`src/machine/usb.go` の `usbStopConfiguration`、`src/machine/machine_rp2040_usb.go` と `machine_rp2350_usb.go` の Bus Reset、`src/machine/usb/cdc/usbcdc.go` の `write`・`kickTx`・`lockLifecycle`・`stop`・`reset`、`usbcdc_txlock_cores.go` の `lockTx`。

### 統合案 — T16 cores で明示的に選ぶ追加試行

1. **通常試行を既定とする。** 現行 T16 と同じ刺激順、1 回のポートリセット、標本、判定条件を維持する。writer は起動要求が来るまで実行しない。通常試行のオープンから終了までに追加試行を自動実行しない。
2. **追加試行は別呼び出しで選ぶ。** RP2040／RP2350 の cores だけで、例えばホストの `-cdc-tx-reset` を明示した実行を受け付ける。tasks／RA4M1 を指定した場合は USB を開く前に拒否する。既存の arm・reset・再構成の手順を共有し、writer 操作と競合証拠の判定を追加試行に限定する。走行中は core 1 と共有される非 EP0 バッファ語や PID を採取しない。
3. **試行の所有権を検証する。** 現行の nonce と ticket を使い、writer は ticket が安定した状態で nonce を取得する。class stop の記録は現在 arm 中の ticket に一致するときだけ採用する。host のリセット要求と Default 採取を照合し、それでも識別できない複数の停止イベントは観測不能として扱う。IRQ は停止要求を発行するだけとし、writer の終了確認は IRQ 外で行う。
4. **復旧と残留を分ける。** 投入数と時間に上限を設ける。終了通知と進行中の Write の区間をそれぞれ取得する。再構成後は既知 nonce の旧 writer フレームも記録し、有限の読み取り期限の中で新エコーを探す。保持 ring 由来のデータを即 FAIL にせず、要求した新エコーが返らない場合や、明示した許容条件に反するデータを分けて判定する。内部の旧 USB 転送の再アームを主張する場合は対応する追加証拠を要求する。
5. **判定を独立させる。** 既定の通常試行と追加試行には、それぞれの CSV の mode・nonce・判定を持たせる。既定試行の PASS/FAIL は追加試行に依存しない。追加試行は区間の重なりが未観測なら競合項目を NOT_TESTED とし、取得済みの通信・内部状態の結果は保持する。計測不能は ERROR、実際に開始したフェーズの期限超過は TIMEOUT、有効な証拠に基づく仕様・試験条件の不一致は FAIL とする。500 ms で進行中の Write が終了するという判定にはしない。

### 廃止後の確認

T16 は Pico・Pico 2 の tasks/cores と UNO R4 WiFi の tasks、T20 は Pico・Pico 2 の cores でビルド成功。Linux ARM64 で両ホストバイナリのビルド、共通判定の `go test`、`go vet` が成功した。gofmt と `git diff --check` を確認し、未追跡ファイルも `git diff --no-index --check` で検査した。既存 T16 の結果 CSV 3 件は作業前後で SHA-256 が一致した。

## T16 への統合後の静的レビュー

- **通常試行の独立性。** 競合試行は `-cdc-tx-reset` で別途実行する。ホストは開始前に RP2 cores の manifest を要求し、firmware の vendor handler も同構成でだけ起動要求を受け付ける。通常試行では worker goroutine が存在せず、非 EP0・PID の判定と単一エコーを従来どおり行う。競合試行では非 EP0・PID を採取しない。モードが違う標本は ERROR。 [実行モード](pc/main.go) · [RP2 プローブ](pico/rp2.go)
- **試行と同期。** USB IRQ 所有の core 0 が、有効な arm ごとに一度だけ worker を予約する。main はローカル IRQ マスク内で起動要求と nonce を取得し、マスク解除後に goroutine 引数として nonce を渡す。従来の二分された nonce の atomic mailbox を廃止した。core 1 は Write 試行区間を atomic で公開し、終了時に使用中フラグを解除する。新規 arm は旧 worker が使用中なら拒否される。IRQ から writer の終了を待たない。 [ファームウェア](pico/main.go) · [cores の writer](pico/cores.go)
- **重なりの証拠。** 最初の class stop callback で同一試行の Write マーカーを読み、最初の Default 標本までの callback 数を最大 2 で記録する。正しい nonce とモード、一度の stop、有効な Default 標本が揃った場合に API 試行区間の重なりを判定する。未観測は NOT_TESTED、複数の stop や標本欠落は ERROR。マーカーは CDC 本体の停止処理より後で観測され、USB バス上の送信や内部ロックとの重なりを示さない。既存の Linux ホストで取得できるのはポートリセット要求と診断標本までで、外部リセット等が近接する場合の厳密な因果関係には同期トレースが必要。
- **背圧と復旧。** 16 バイトを最大 16 回投入するため、worker 単独の最大送信量は参照 TinyGo の CDC TX ring 512 バイトを下回る。既存データによる背圧、Write 中と同期ポートリセット中の待ち時間は依然として別途考慮が必要。停止要求と最後の Write の開始は近接し得る。新しいロック待ちを IRQ に追加していない。復旧時は同じ nonce の既知 writer フレームを証拠として保存し、分割受信を組み立てながら新エコーを合計 1.5 秒の窓で要求する。未知のフレーム、過剰な既知フレーム、期限超過は別々に扱う。 [ホスト判定](pc/trial.go)

TinyGo の既存 CDC 状態共有、実際の USB 送信とリセットの重なりを観測できる頻度、旧試行の異常終了後の復旧は実機未確認。通常試行を始める前には、競合試行からデバイスが回復し、旧データが残っていないことを前提とする。残留データを黙って捨てる処理は加えていない。

## R01〜R09 再レビュー

| 指摘 | 根拠と確認結果 |
| --- | --- |
| R01 | RA4M1 の DATA0 にはバス観測が必要なので判定から除外した。さらに、参照 TinyGo の `usbBusReset` は `BEMPENB.Set(1)` で DCP の bit 0 を残す。旧判定は IRQ 語全体がゼロという条件だったため正常状態を FAIL にできた。pipe 1〜9 の usage と IRQ enable に限定し、DCP を含む生値は診断用に残す。 |
| R02 | 競合項目だけが NOT_TESTED で、writer 終了、新エコー、残りの必須項目の PASS が揃った試行だけ反復を許可。旧フレームの次に新エコーが来ることと、writer がすでに終了していることを両方確認する。前提未成立、採取不能、他の未検証は中断条件に残る。集約結果に NOT_TESTED を保持する。 |
| R03 | 1 回の Write に 1 つの 16 バイト試行フレームを対応させ、500 µs 間隔で Write を発行する。従来の 10 ms の待機に比べ先頭フレーム受信からリセット要求に移る付近で Write を試す間隔を短縮した。16 フレーム・256 バイトの上限は維持し、ロックや人工的な長いブロックは加えていない。狙いは試行間隔の短縮で、ポートリセットの遅延分布次第では送信窓を過ぎる。改善率は実機未測定。 |
| R04 | 通常・競合とも class stop を独立判定。構成済みから有効な Default 標本までの一度を PASS、ゼロを FAIL、複数で帰属不能を ERROR とする。 |
| R05 | RP2 はアドレス 0 と SIE_STATUS の BUS_RESET が非保留、RA4M1 は同一 INTSTS0 読取りで DVSQ Default と DVST が非保留であることを、core 0 のローカル IRQ マスク内で採取の前後に確認する。RA4M1 は旧標本の Configured も要求する。ハードウェア遷移直後で ISR 保留中の値を使わず、短い Default 区間を取り逃した場合は ERROR とする。有効標本での旧論理状態残留や class stop 欠落とは判定を区別する。端点ごとの MMIO 同時ラッチや ISR 終了時刻の証明は提供しない。 |
| R06 | リセット前に受け取ったフレーム数を最終 Write 回数から引き、復旧後の受信上限とする。writer 自体は 16 回で打ち切るため、事前 1 フレームなら事後の上限は最大 15。既知フレームは証拠として残し、新エコーは別に照合する。 |
| R07 | core 1 の Write ごとに戻りバイト数とエラーを確認。短い Write またはエラーで次の投入を停止し、終了後に合計値と最初のエラーを nonce 付きでホストに公開する。初回フレームが取得できなかった場合も可能なら報告を読む。TinyGo の戻り値とホストがバス経由で受信したバイト数は独立した証拠。 |
| R08 | RA4M1 の正常系、残留 data-pipe IRQ、class stop 欠落、Default 観測不能、NOT_TESTED 継続条件、書き込み統計とフレーム上限を合成入力で確認した。 |
| R09 | 集約前に定義済みの六値を検証し、空文字や未知値を ERROR にする。空のチェック集合は引き続き NOT_TESTED。 |

### Go ソース全体の確認結果

- `firmware/main.go`、`rp2.go`、`rp2040.go`、`rp2350.go`、`ra4m1.go` を照合した。ハードウェア状態は読み出しだけ。通常試行の内部状態は core 0 の main と IRQ に限定し、競合試行中は非 EP0 DPRAM と PID を採取しない。arm ごとにスロットを初期化し、ホストが protocol version・nonce・slot・layout・mode を照合する。
- `firmware/cores.go`、`tasks.go` を確認した。最終 Write 統計は core 1 が新規起動時に初期化し、書き込みが完了してから atomic busy を解除する。core 0 は busy 解除を読んだ後にだけ累積値にアクセスする。同一 IRQ の途中で別試行の起動要求は入らない。試験用の停止処理は atomic による次回投入の抑止までで、進行中の Write を中断しない。TinyGo 内の CDC 状態共有や同期ポートリセットの無期限待機の可能性は残る。
- `pc/main.go`、`trial.go`、`usb_linux.go`、`evidence_test.go` を確認した。ハンドルは単一のホスト実行経路が所有し、必要時は同じ物理ポートで再取得する。既知 writer フレームと新エコーの受信は一つの期限を共有する。通常試行の判定、競合観測、試行継続可否を分けて扱う。強制リセットや実機上での確認は今回行っていない。

## T16 競合試験の Bulk IN overflow

- **ホスト受信バッファの不足を確認した。** 旧 `readStressEcho` は 16 B の試験フレームの未充填部分を `bulkWithin` に渡しており、libusb の受信要求が最大 16 B、途中まで受信していればそれ未満だった。競合時の Reset 前の最初の writer フレームと通常エコーも、16 B の配列を直接 Bulk IN に渡していた。対象 CDC Bulk IN `0x82` の `wMaxPacketSize` は 64 B。TinyGo の `src/machine/usb/cdc/usbcdc.go` の `sendFromRing` はリング上の連続データを最大 USB パケットサイズまで取り出すため、16 B ごとの `Write` 境界は USB パケット境界にならない。 [ホスト試験](pc/trial.go) · [libusb の Bulk 転送と overflow](https://libusb.sourceforge.io/api-1.0/libusb_packetoverflow.html)
- **実測との対応。** 2026-12-26 の試験では writer が Reset 前に 4 回、計 64 B の Write から復帰し、ホストは 16 B を 1 フレーム受信した。その後の 16 B の Bulk IN 要求で `LIBUSB_ERROR_OVERFLOW (-8)` が発生した。残留フレームをまとめたパケットなら旧バッファを超え得る。受信要求が USB パケットの倍数に揃っていなかったという試験側の欠陥は静的に確認できるが、失敗したパケットの実長と内容はバスキャプチャがなく未確認。overflow 時の libusb の報告長はパケット長の証拠に使えない。 [予備試験報告](REPORT.md) · [libusb の Bulk 転送と overflow](https://libusb.sourceforge.io/api-1.0/libusb_packetoverflow.html)
- **判定境界。** 構成記述子で 64 B を確認し、Bulk IN は常に 64 B の受信領域を使用する。16 B の組み立ては別層で行い、同じ転送の複数フレームと、後続転送で完成する端数を保持する。競合時の Reset 前は、既に受信したチャンク内の全 writer フレームを確認して数える。端数があれば同じ期限内に完成させ、旧側の端数を Reset 後に引き継がない。Reset 後は writer の最終報告回数から Reset 前の受信回数を引いた上限を適用し、nonce と期待した新エコーを照合する。同じチャンクでエコーの後ろに受信済みの余剰データがあれば記録して FAIL とし、確認後に余分な Bulk IN は発行しない。 [フレーム判定](pc/trial.go)
- **時間とエラー。** 通常エコー、Reset 前の writer 受信、Reset 後のエコーで、各受信フェーズの 1.5 秒を全チャンクで共有する。Reset 前に必要な writer フレームと境界が期限内に成立しなければ NOT_TESTED。Reset 後のエコー期限超過は TIMEOUT。未知フレームは Reset 前なら前提を検証できない ERROR、Reset 後なら試験データ不一致の FAIL。途中の転送エラーは受信済みデータから PASS に読み替えない。通常の受信チャンクとエラー時に確実に得られた部分データは観測欄に記録し、overflow 時の不確かなデータは判定に使わない。 [libusb の同期 I/O](https://libusb.sourceforge.io/api-1.0/group__libusb__syncio.html)

## 2026-12-26 競合成立 0/20 を受けた試験方式の再レビュー

過去 2 回の 10 試行 CSV では、各試行の最初の writer フレームをリセット前に 1 件受け取った後、試験用 class stop callback までに 2〜7 回の 16 B Write が復帰していた。callback における Write 進行中マーカーは 20/20 回で false。ホストの同期 `libusb_reset_device` 呼び出しは 161〜180 ms だったが、これは OS の構成復元を含む全体時間であり、リセット指示から callback までの遅延として使えない。個々の Write 所要時間も未計測。旧方式は 500 µs 間隔の 16 B Write を最大 16 回、合計 256 B に制限するため、TinyGo の 512 B TX リング単独では空き待ちを強制できなかった。 [旧予備試験](REPORT.md) · [CDC Write](../../tinygo/src/machine/usb/cdc/usbcdc.go)

### 新方式の静的確認

| 観点 | 根拠と結論 |
| --- | --- |
| 競合窓 | 34 個の nonce 付き 16 B フレームを 544 B の単一 Write に渡す。ホストは writer 起動後の Bulk IN を停止し、EP0 status の `started && active && calls==0` を 2 ms 以上離して 2 回確認してからポートリセットを発行する。リングが空なら 512 B を投入後に残り 32 B の空きを待つ。物理的な IN トークンやリング空き量は直接採取しないため、ブロック箇所の成立は推論である。 |
| コア間同期 | core 1 の開始・終了 tick と active bit は 32 bit atomic で公開し、core 0 の USB IRQ が読み出す。core 0 の callback tick と標本は同じ core 0 で扱う。終了後の Write 戻り値とエラーは `workerLive=false` の atomic 公開後だけ読む。RP2 runtime の tick は起動後の共通ハードウェアタイマーをマイクロ秒で読み、uint32 に縮めた値は約 71.6 分で一周するため、5 秒以下の区間だけを減算で比較する。ホストの壁時計とは同期しない。 |
| 計測時点と偽判定 | `writerStartTick` は Write 呼び出し直前、`writerEndTick` は戻り直後。`writerStopTick` は CDC 本体の stop 後に走る試験用 callback で採取する。callback の tick と active 読取りは別命令なので、ごく近接した境界では重なりを取り逃す可能性がある。PASS は active bit と tick 区間の双方を要求する。内部 lock、DPRAM、実際の USB バス転送との競合を示す判定値は作らず、観測欄に NOT_TESTED と明記する。 |
| 復旧と背圧 | TinyGo の CDC stop は TX ring を保持し、再構成時の reset callback が TX pump を再開する。ホストが writer 終了を先に待つとリング満杯のまま停止するため、再構成後は 64 B Bulk IN を読みつつ EP0 status で終了を確認する。最初の status が終了済みなら旧データを後段のエコー照合で識別する。読んだフレームの端数は同じ reader に保持し、新エコーまで渡す。 |
| 上限と分類 | writer の寄与は 544 B、旧フレームは最大 34 件。復旧の旧データ受信・writer 状態確認・新エコーは同じ 2 秒 deadline を使用する。未知のフレームと送信数超過は FAIL、転送・状態取得の期限超過は TIMEOUT、不正な診断形式は ERROR。同期 libusb reset 自体にはキャンセル可能な期限がない。前提の active が成立しない場合は reset を発行せず NOT_TESTED、writer が残り得るため次の試行へは進まない。 |
| 通常試験と残存範囲 | `-cdc-tx-reset` なしでは writer は起動せず、通常の 16 B エコーと状態判定を使用する。RA4M1 と tasks は同じ経路。別試行 nonce と既知フレームの照合を維持する。CDC 内部のクリティカル区間と Bus Reset の厳密な重なりには TinyGo 内部トレースまたは同期外部計測が必要で、今回の試験だけでは検証できない。 |

この節は変更後の**静的**評価である。新方式の競合成立率、リセット中の CDC Writer の実際の帰結、回復成功率は実機未測定。元の 20 試行と記録は変更していない。

時刻基準は [RP2 runtime](../../tinygo/src/runtime/runtime_rp2.go) と [RP2 timer](../../tinygo/src/machine/machine_rp2_timer.go) を参照した。

## 2026-12-26 PID事前条件修正の静的レビュー

RP2040の正式反復2試行目はslot 0の内部PIDが `0x07` で、従来の「Reset前にbulk PID bit `0x30` が立つ」前提を満たさなかった。単一のbaselineエコーだけでは連続試行の開始状態によって非初期値を保証できない。今回のホスト修正は、通常のCDCエコーと再arm後のslot 0でこの前提を確認する。PIDレジスタの直接操作や事後判定の緩和はない。

| 観点 | 静的結論 |
| --- | --- |
| 偽PASS | PID事前条件が成立しないままResetへ進まない。エコーは試行nonceと追加回数ごとに異なるタグを含み、OUT長とIN完全一致が必要。再構成PIDは従来どおり `0x07` を要求する。 |
| 偽FAIL・観測不能 | 最大2件の追加転送でもPID bitが変わらない場合はNOT_TESTED。USB転送エラーや不一致は既存の分類に従い、PID値の未成立をTinyGoのFAILに変換しない。 |
| 採取・試行間状態 | 診断armの最終ワードはslot 0を固定する。追加エコー後に再armすると同じnonceの旧slotを消して新slotを採取する。最終標本のPIDで前提を判断する。新しい試行は独立したnonceを使う。 |
| 他の状態と時間 | エコーは構成済みCDC bulkに限定し、Interface/Remote Wakeup/論理Haltの制御要求を再送しない。追加転送はReset前のタイミングとPID履歴を意図的に変えるため、通常試験の刺激条件として記録する。再armにより5秒の観測窓を更新する。 |
| 適用範囲 | Pico/Pico 2の通常試行のみ。cores競合試行のwriter窓、RA4M1のpipe診断、Default標本、再構成後の通信判定は変更しない。 |

コード上の回数上限、同一試行の再arm、転送結果の確認を静的に確認し、ホストのビルド・単体試験・vetでコンパイルと判定条件を確認した。ハードウェア上で追加エコーが確実に内部PIDを変える頻度と、タイミングへの影響は未測定。実機試験は行っていない。
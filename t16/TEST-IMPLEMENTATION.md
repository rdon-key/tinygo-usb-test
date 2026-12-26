# T16〜T20 Bus Reset 修正検証の実装と静的確認

初回実装の記録と、末尾に統合後の実装記録を掲載する。現在の有効な試験は T16。実行方法と静的レビューは [README.md](README.md) と [TEST-REVIEW.md](TEST-REVIEW.md) を参照。

対象は TinyGo の `fix/rp2040-usb-bus-reset` 作業差分。T16〜T20 のファームウェア 20 構成をビルドし、Linux ARM64 でホスト 5 バイナリと判定テストを確認した。物理 USB 機器へのアクセス、書き込み、試行は実施していない。既存の T16 CSV 3 件は作業前後で SHA-256 が一致した。

## 試験番号と検証範囲

既存の最終番号は T16。通常の Bus Reset、別 EP 完了を挟む制御転送、旧制御転送の中断、別コアの書き込みを、それぞれ刺激と失敗条件が独立する単位に分けた。各試験は固有の build ID、ファームウェア、ホストバイナリ、出力先を持つ。共通処理は T16 のソースをビルド時に共有する。

| 試験 | 刺激と判定 | 対応する TinyGo 差分 |
| --- | --- | --- |
| T16 | 通常のポートリセット 1 回。旧 Configuration、alt 1、Remote Wakeup enable、論理 Halt、クラス準備、非 EP0 の解放、最初の再構成標本と CDC エコー。 | 共通の論理状態更新、RP2 の非 EP0 無効化、再構成時のバッファ制御と PID、RA4M1 の既存 Bus Reset 経路の共通化に対する回帰確認。 |
| T17 | 193 バイト応答の完全一致。制御 IN を止めた間の別 EP 完了後に残りのパケットが順に返るかを外部トレースで検証。RA4M1 でも長い EP0 応答を同条件で確認できる構成。 | RP2 BUFF_STATUS bit 0 による継続条件と W1C 順序。RA4M1 の EP0 回帰確認。 |
| T18 | 長い EP0 IN 応答の途中で Bus Reset。リセット後の Default 標本で offset=0 かつ data=nil。 | RP2 の Bus Reset による旧 EP0 継続状態の破棄。 |
| T19 | 長い EP0 IN 応答の途中で新規 SETUP。新規ハンドラ内の offset=0、data=nil、旧ペイロード非混入。 | RP2 の SETUP による旧 EP0 継続状態の破棄。 |
| T20 | core 1 の試行固有 CDC IN フレームを受信した後にリセット。Write 試行区間と class stop の重なり、論理状態解除、再構成、CDC エコーを確認。 | cores での停止・再構成と並行 CDC TX に対する回帰確認。 |

## 変更ファイルと設計

- `t16/pico/main.go` は CDC を維持し、非 0 alternate を持つベンダー interface 2 を追加する。Host が合法な SET_INTERFACE と広告済みの Remote Wakeup 設定を送る。既存の class stop/start callback に小さな観測処理を登録し、存在する既存ライフサイクルを利用する。診断 handler の index 2 は TinyGo の 3 要素の配列内。
- `t16/pico/{rp2,rp2040,rp2350,ra4m1}.go` にハードウェア差を分離。RP2 は共通の DPRAM 配置、MCU 個別の ADDR_ENDP、CDC 3 方向の Enable とバッファ語、配列の EP1 IN／EP2 IN／EP2 OUT を読む。RA4M1 は USBFS DVSQ、data pipe の usage と IRQ mask、DCPCTR を読む。RA4M1 の制御レジスタには書き込まない。使用中の非 EP0 FIFO 等の読み出しやハードウェア所有権を変える操作は行わない。
- `t16/pico/{cores,tasks}.go` に実行コアの違いを分離。参照した RP2 の cores 起動経路は core 0 で USB serial 初期化を実行してから二次コアを開始し、NVIC の USB IRQ は初期化側に割り当てられる。AssignCore(0) は RP2 cores で main の最初、割り込みマスク前に 1 回だけ実行する。T20 の writer は別 goroutine で AssignCore(1)。tasks と RA4M1 は単一コア用実装を使う。
- `t16/pc/{main,trial,usb_linux,trace}.go` は共通の libusb ポート探索・claim、記述子検査、nonce、証拠のデコード、結果集約。T17〜T19 のパケット順序判定は、USB 機器を開かずにキャプチャから実行できる。`evidence_test.go` で有効／不正スナップショット、旧値未成立、FAIL と ERROR の混在、EP0 3 試験の証拠不足と旧継続状態の残留を検証する。
- `t16/{go.mod,build-firmware.ps1,README.md}` と `t17/README.md`〜`t20/README.md` は、依存範囲、明示した scheduler、manifest の生成、各試験の刺激・合否・制約を定義する。プローブは checkout の内部シンボルに依存する。manifest に HEAD、追跡ファイル作業差分、コンパイラの版とハッシュ、fixture、UF2/BIN の SHA-256 を記録する。ホストは firmware から得た埋め込み ID を照合してから試験する。

## 実装後の静的レビュー

| 観点 | 根拠と残る制約 |
| --- | --- |
| 採取の発行と試行間の状態 | arm の 4 語を順に受理し、最新の試行だけを採取。各標本を一時配列で組み立ててから USB IRQ 所有コアで公開する。USB 応答の slot・layout・nonce・magic を検証。旧標本や欠落を初期化成功には使わない。新規エコーは pre/post で区別し各試行の nonce を入れる。前回のデータを読み捨てて見えなくする処理は入れていない。 |
| Reset 完了と観測時点 | RP2 アドレス 0 または RA4M1 の DVSQ Default はポーリングによるハードウェア標本。class stop は別に記録し、ISR exit と同一視しない。再構成値はホストの alternate 復元後の読み出し結果から逆算せず、最初の class start で保存する。ポーリングで取り逃した場合は ERROR。Linux の同期 reset に独立した厳密な期限はない。 |
| 偽 PASS と偽 FAIL | 初期化項目は非既定の基準値を要求。EP0 STALL 生値と無効非 EP0 のバッファ残値を仕様 FAIL に使わない。権限、対象不明、捕捉不能は ERROR、実施しても条件を作れなかった項目は NOT_TESTED、刺激後の転送期限超過は TIMEOUT。物理ポートで再取得する場合も build ID と nonce を照合する。 |
| 観測の影響 | ポーリング区間の IRQ 禁止は局所的。採取はスロットごとに一度で、ハードウェア値を順次読む。初期化時の firmware の Detach/Attach と arm 用 USB 要求、採取と callback に実行時間が掛かる。物理バスとの完全な同時ラッチは得られない。ループの sleep は厳密なサンプリング周期を与えない。 |
| cores の排他 | probe の通常状態は core 0 の IRQ と main のみ。T20 の書き込み開始依頼、nonce、試行区間の記録には 32-bit atomic を用い、競合する非 EP0 DPRAM と内部 PID は T20 では採取しない。probe のロック待ちは追加していない。クラス停止時の区間マーカーは Write 直前から直後を囲む。TinyGo が保持したロック、内部アクセスの実順序、既存の CDC line-state 共有までを証明しない。 |
| RA4M1 回帰 | T16 の論理状態と pipe 解放・復帰、T17 の EP0 応答を RP2 と共通のホストで評価可能。RA4M1 の pipe PID の NAK/BUF/STALL は USB データトグルと区別する。旧版との実機比較は未実施。 |

## ビルドと静的検証

ファームウェアは TinyGo `0.46.0-dev-019d4561`（Go 1.27.1、LLVM 22.1.4、windows/amd64）の `build/tinygo.exe` と、同 checkout を指す `TINYGOROOT` を使用。HEAD は `019d456185ba701871ec2015ed868f3559ebfe3d`。manifest に記録した作業差分 SHA-256 は `effb5f342ccc3e06cbaee4157927c21b173ea123296f3ae01c891714335ded4d`。参照ツリーに元からあったサブモジュール差分もハッシュには含まれる。ビルドは `-target`、`-scheduler`、`-serial=usb` を明示した。成果物と manifest はローカルの `%TEMP%/t16-test-implementation/final` にある。

| 試験 | Pico tasks | Pico cores | Pico 2 tasks | Pico 2 cores | UNO R4 WiFi tasks |
| --- | --- | --- | --- | --- | --- |
| T16 | OK | OK | OK | OK | OK |
| T17 | OK | OK | OK | OK | OK |
| T18 | OK | OK | OK | OK | 対象外 |
| T19 | OK | OK | OK | OK | 対象外 |
| T20 | 対象外 | OK | 対象外 | OK | 対象外 |

Linux ARM64、Go 1.27.4、libusb 1.0.28 上で `go build` により T16〜T20 の 5 バイナリを確認し、`go test -v ./pc` と `go vet ./pc` は成功。Go ファイルは gofmt 済み。両リポジトリで `git diff --check` を実行し、未追跡の実装ファイルも `git diff --no-index --check` で検査した。

## 未検証事項と残課題

- T16 の Default 標本が取得できる頻度、RA4M1 の旧版と現差分での実動作、RP2／RA4M1 の最初の DATA0 は未測定。USB トークンのキャプチャと、必要に応じて ISR 終了点を同期観測できる設備が要る。Remote Wakeup は論理 enable だけが対象。
- T17 の別 EP 完了だけが保留された厳密な IRQ 入口の状態、EP0 OUT 完了との競合、T18・T19 の途中打ち切りは実機未確認。トークンを制御できるホストとキャプチャが必要。ファームウェア側の刺激応答と証拠判定は実装済み。解析器固有のキャプチャ生成・正規化は未実装で、解析器出力を文書化した JSON 形式に変換する必要がある。
- T20 の Write と class stop が重なる頻度、停止後再アーム、内部の競合やデッドロックの有無は未測定。単発の合格が示す範囲は当該試行の観測と復旧。内部の厳密な衝突点や再現頻度を評価するには、同期トレースと反復試験が要る。

## T16 cores への統合後

T17〜T19 専用の処理、設定、ディレクトリが残っていないことを確認し、T20 の専用試験 ID、ビルド指定、README とディレクトリを廃止した。同じ T16 ファームウェアと Linux ホストバイナリで通常試行と RP2 cores 限定の `-cdc-tx-reset` を実行できる。モードごとに別の呼び出し、CSV、判定を使う。

| 変更箇所 | 内容 |
| --- | --- |
| `t16/build-firmware.ps1` | T16 固定の manifest とファームウェアを作成。target と scheduler を明示。 |
| `t16/pico/{main,cores,tasks,rp2}.go` | RP2 cores でだけ arm 後の writer を起動。nonce を goroutine 引数で渡し、旧 worker が未終了の間は次の arm を拒否。最大 16 フレームの送信、最初の class stop マーカーと停止回数、競合試行のフラグを採取。通常試行では writer を起動しない。 |
| `t16/pc/{main,trial,usb_linux}.go` | モードの選択と CSV の分離、競合標本の妥当性確認。既知の旧 writer フレームを記録しながら、同じ 1.5 秒の受信窓で新エコーと照合。 |
| `t16/pc/evidence_test.go` | 対象制限、正常と競合の独立判定、重なり未観測・停止の曖昧さ、分割受信・同じ試行の旧フレーム・別 nonce・エコー欠落・過剰フレームの判定を追加。 |
| `t16/README.md`・`t16/TEST-REVIEW.md` | T20 の手順と証拠の限界を統合。T20 の旧実装と統合後の静的レビューを区別して記録。 |

### 最終ビルドとテスト

| 対象 | scheduler | ファームウェアビルド | 選べる試行 |
| --- | --- | --- | --- |
| Pico | tasks | OK | 通常 |
| Pico | cores | OK | 通常・競合 |
| Pico 2 | tasks | OK | 通常 |
| Pico 2 | cores | OK | 通常・競合 |
| UNO R4 WiFi | tasks | OK | 通常 |

TinyGo は `0.46.0-dev-019d4561`、`TINYGOROOT` は `fix/rp2040-usb-bus-reset` の既存作業ツリー。ビルド成果物と manifest は Windows の `%TEMP%/t16-integrated`。Linux ARM64 の Go 1.27.4 上で `go build -o t16-pc ./pc`、`go test -v ./pc`、`go vet ./pc` が成功。gofmt と Git の空白検査も確認済み。TinyGo 本体と既存の実機試験結果は変更せず、今回の実機試験は未実施。

競合試行の NOT_TESTED と通常試行の合否は独立する。単発の API マーカーを USB 上の送信中の証拠として扱わない。既存 ring による背圧、進行中の Write が戻らない可能性、同期 reset の中断制約は残る。

## R01〜R09 対応とファームウェアディレクトリ改名

`t16/firmware/` にファームウェアを移動した。ビルドとビルド ID 用のソースハッシュを新しいディレクトリに変更した。前節と REPORT にある過去の試験パスは当時の記録として保持した。

| 指摘 | 実装変更 |
| --- | --- |
| R01 | RA4M1 の DATA0 を診断欄に移し、通常試験の合否から除外。パイプ判定を pipe 1〜9 に限定して DCP 用 IRQ を除外。 |
| R02 | 競合項目だけの NOT_TESTED は、writer 終了、新エコー、ほかの必須検査が確認済みなら反復を継続。 |
| R03 | 16 バイトの Write を 500 µs 間隔に変更。最大 16 回・256 バイト、投入期限 500 ms は維持。 |
| R04・R05 | 通常試験にも class stop を追加。Default と割り込み非保留を採取前後で確認する v3 標本に変更。標本欠落は ERROR、有効標本での欠落は FAIL。 |
| R06 | 事前受信した同一試行フレームを、writer の最終 Write 回数で制限する総フレーム数に含める。 |
| R07 | core 1 の Write について、回数、合計戻りバイト数、短い戻り値とエラーを終了後に診断要求で取得。集約結果と CSV に反映。 |
| R08・R09 | RA4M1 の正常判定、反復、旧フレーム上限、Write 統計、未定義の判定値を検証。未知の判定値は ERROR。 |

ファームウェアは従来と同じ TinyGo の実行ファイルと参照作業ツリーで、Pico tasks、Pico cores、Pico 2 tasks、Pico 2 cores、UNO R4 WiFi tasks の全 5 構成でビルド成功。成果物と manifest は `%TEMP%/t16-r01-r09`。Linux ARM64 の既存ビルド環境でホストの `go build`、`go test -v ./pc`（9 テストおよびサブテスト）、`go vet ./pc` が成功。全 Go ソースの gofmt と Git の空白検査を確認した。

TinyGo 本体、S1／S2、既存 T16 の実機結果は変更していない。既存 CSV 3 件の SHA-256 は一致した。実機試験は未実施。競合成立頻度、Default 採取成功率、バス上の DATA0、同期ポートリセットと進行中の Write の待ち時間は未測定。

## T16 Bulk IN 受信処理の修正

| ファイル | 変更内容 |
| --- | --- |
| `pc/usb_linux.go` | CDC Bulk IN の読み出しを、対象構成記述子の最大パケットサイズと同じ 64 B の固定受信領域を要求する経路に集約。overflow 時は libusb のエラーを残し、長さや内容が保証されないデータは判定に渡さない。 |
| `pc/trial.go` | EP `0x82` の `wMaxPacketSize` を検証。64 B の転送受信と 16 B のフレーム組み立てを分離し、同じチャンクの余りを保持。通常エコーと競合時の Reset 前後で共用する。Reset 前に読み取った全 writer フレームを記録して Reset 後の上限に反映する。未知のフレームやエコー後の受信済み余剰バイトは明示的に判定し、raw の受信チャンクを CSV の観測欄に保存する。受信フェーズ全体の期限は各 1.5 秒。 |
| `pc/evidence_test.go` | 64 B の一括受信（旧 3 フレームと新エコー）、分割と端数保持、Reset 前の複数フレームと端数、異なる nonce、エコー後の余剰、旧フレーム上限、途中エラーと部分データ、最大パケットサイズ不一致を合成入力で検証。 |

R02 の継続条件と競合判定は変更していない。TinyGo 本体、ファームウェア、既存の実機試験結果は今回変更していない。以前からの `REPORT.md` の追記はそのまま保持した。実機試験は再開していないため、変更後の RP2040 での overflow 解消と競合成立率は未測定。

Linux ARM64 の一時ディレクトリ（Go 1.27.4、libusb 1.0.28）で、`go build -o t16-pc ./pc`、`go test -v ./pc`（12 テストと 13 サブテスト）、`go vet ./pc` が成功した。ローカルで gofmt と `git diff --check` も確認した。

## T16 競合成立率を高める試験方式の実装（2026-12-26）

前回の新規 20 試行では競合項目がすべて NOT_TESTED だった。各試行で 2〜7 回の短い Write が stop までに戻り、旧方式の総投入量 256 B は TinyGo CDC TX ring の 512 B より小さい。各 Write の実行時間とリセット開始から class stop までの遅延は当時の CSV では個別に取得できない。既存結果は変更していない。

| 変更ファイル | 今回の変更 |
| --- | --- |
| `firmware/cores.go` | 34 件の nonce 付き 16 B フレームを 544 B の単一 Write として core 1 に投入する。32 bit atomic で Write 開始・終了 tick、進行中・開始済み・復帰回数を公開。USB IRQ の core 0 で採った試験用 class stop callback tick とともに 56 B 診断応答へ格納。終了後に戻りバイト数とエラーを公開。 |
| `firmware/main.go`／`tasks.go` | 最初の試験用 class stop callback の tick を記録。tasks／RA4M1 には処理なしの定義だけを追加し、通常試行の刺激と判定を維持。 |
| `pc/usb_linux.go` | writer 診断の各 control 転送に残り期限を渡せるようにする。通常の control 転送の 1.5 秒設定は維持。 |
| `pc/trial.go` | 起動後は Bulk IN を読まず、EP0 の進行中報告を 2 ms 以上離して 2 回確認してから Reset を発行する。ホストの Reset 開始・終了を RFC 3339 と単調経過時間で CSV 観測欄に記録。再構成後は Bulk IN と EP0 status を交互に使い、ring を排出しながら writer 終了を待つ。旧データと新エコーは同一 reader・合計 2 秒期限・最大 34 フレームの上限で照合。callback の進行中 bit と Write 前後の device tick の双方から API 呼び出し区間の重複を判定。内部競合は NOT_TESTED として観測欄に明記。 |
| `pc/evidence_test.go` | 進行中／終了時の診断形式、tick の wrap、stop の曖昧さ、旧データの一括・分割受信、drain 中の終了、未知フレーム、34 件上限、期限超過、エコー後の余剰を合成入力で検査。 |
| `README.md` | 新しい刺激、診断プロトコル、時刻の意味、判定と観測範囲、復旧上限を記載。 |

### 設計と静的レビュー

- host が Bulk IN を発行しない間、空の TX ring に対する 544 B Write は 512 B まで投入した後に空き待ちに入る。EP0 の進行中 status を 2 回確認して Reset する。ring 占有率は直接観測しないので、「内部の空き待ち」を実測 PASS としない。2 回の status は call bracket の継続を示すが、内部ロックや DPRAM 操作の位置を示さない。
- `writerLive` の atomic release/acquire より後にだけ core 1 の非 atomic な戻りバイト数とエラーを読む。開始・終了 tick と進行中 bit は atomic、stop tick は core 0 専有。callback tick は CDC 自身の stop callback より後で、active bit との読み出し間には短いずれがある。tick は uint32 マイクロ秒の減算で 5 秒以下だけを比較する。ホスト時計とデバイス時計の同期は仮定しない。境界近傍の未確定は NOT_TESTED に保つ。
- 再構成後に先に writer 終了を待つと、満杯の ring を解放できない。読み出したチャンクを 16 B フレームへ分割して nonce と内容を検査し、writer 終了後の残りを同じ reader で新エコーまで照合する。writer の戻り 544 B はバス受信量と別の証拠。データに不一致がある場合、既知フレームで隠さず FAIL とする。
- pre-reset の進行中 status 確認は 1.5 秒、post-reset の旧データ受信・状態確認・新エコーは合計 2 秒、writer 総量は 544 B。同期 `libusb_reset_device` 自体は OS のブロッキング呼び出しで厳密な全体期限を付けられない。active が確認できない試行はリセットせず、writer が残る可能性があるため繰り返さない。
- 通常試行の USB 構成状態、クラス停止、再構成、CDC エコーの判定と、tasks／RA4M1 の制御経路は変更していない。内部 critical section やハードウェア DMA/DPRAM の衝突には追加計測が必要。新方式の競合成立頻度と実機復旧は未測定。

### 検証

`fix/rp2040-usb-bus-reset` の既存作業ツリー、TinyGo `019d456185ba701871ec2015ed868f3559ebfe3d`、デフォルト最適化、`-serial=usb`、明示 scheduler でファームウェアをビルドした。成果物と manifest は `t16/results/t16-ring-block-build-final-20261226/` に別名で保存した。

同フォルダには静的レビュー途中の成果物も残る。次の実機試験で使用する候補は下表の最終 BuildID に一致する manifest とファームウェアに限る。

| Target | Scheduler | 最終 BuildID 先頭 | ビルド |
| --- | --- | --- | --- |
| pico | tasks | `f7a80e5c` | 成功 |
| pico | cores | `9013f724` | 成功 |
| pico2 | tasks | `d67f17c6` | 成功 |
| pico2 | cores | `3e4e362a` | 成功 |
| arduino-uno-r4-wifi | tasks | `1f8f650e` | 成功 |

Raspberry Pi 上の Go 1.27.4／libusb 1.0.28 で `go build -o t16-pc ./pc`、`go test -count=1 -v ./pc`、`go vet ./pc` が成功。Windows 上の Go 1.27.1 で変更した Go ソースに `gofmt` を適用し、`git diff --check` が成功した。実機試験、TinyGo 本体の変更、コミット、push は行っていない。

## 2026-12-26 T16通常試行のPID事前条件

RP2040正式反復の2試行目では、Reset前の内部bulk PIDが `0x07` のままであり、再構成時の `0x07` への初期化を判定できず `NOT_TESTED` となった（観測は [REPORT.md](REPORT.md)）。これは事前条件不足で、PID初期化のFAILではない。

変更は `t16/pc/trial.go` と `t16/pc/evidence_test.go` のホスト側に限る。RP2の通常試行は、従来どおりCDCライン設定、試行nonce付きのbaselineエコー、alternate 1、Remote Wakeup、論理Haltを設定してarmし、slot 0を読む。旧bulk PID bit `0x30` が立っていなければ、`pid-01`、必要なら`pid-02`という別内容の16 Bエコーを追加する。各エコーのOUT長とIN完全一致を確認後、同じ試行nonceで再armしてslot 0を固定・再取得する。追加は最大2回。最後まで非初期PIDを観測できなければ `RP2 bulk PID precondition=NOT_TESTED` としてReset前に終了する。非初期状態なら新しい判定項目をPASSとしてResetに進み、再構成時PID `0x07` との比較を維持する。PIDへの直接書込みはしない。

静的レビューでは、再arm時にファームウェアの診断ハンドラが旧slotを消去し、同じnonceで新しいslot 0を採取することを確認した。追加転送のエコーを読み切ってから再armするため、スナップショットは転送途中のPID値を意図しない。異なるフレーム内容により、先行エコーの残留を新しいエコーのPASSと誤認しない。通常のCDC転送が実際にbulk PIDを変えるかは実機未検証であり、最大2回でも変わらなければNOT_TESTEDのままにする。追加転送はReset前の所要時間とUSBの転送履歴を変えるが、armを再実行して5秒の採取窓を更新する。Configuration、alternate、Remote Wakeup、論理Haltの設定値は変更しない。新しい判定前提は通常のPico/Pico 2だけに適用し、RP2 coresの競合試行およびRA4M1の処理には適用しない。既存のBus Reset後の状態・CDC復旧の期待値は変更していない。

検証はRaspberry PiのGo 1.27.4で `go build -o /tmp/t16-pid-precondition-pc ./pc`、`go test ./pc`、`go vet ./pc` が成功した。変更したGoファイルには `gofmt` を適用した。単体試験は初期PID `0x07` が未成立、`0x17`/`0x27`/`0x37` が成立、未成立時の厳格なNOT_TESTED、成立後に再構成PIDが `0x07` 以外ならFAIL、追加エコーの識別子が異なることを確認する。最初のテスト実行ではテスト用再構成標本のstate設定漏れで失敗したため、テストデータを修正して再実行した。ファームウェアは変更しておらず再ビルドしない。実機試験、Git操作、マイコン交換は行っていない。
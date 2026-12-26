# RP2 USB Bus Reset 構成ライフサイクルの見直し

対象は TinyGo の `fix/rp2040-usb-bus-reset`、ベース `019d456185ba701871ec2015ed868f3559ebfe3d`。[REVIEW.md](REVIEW.md) の指摘を受け、構成状態の共通化、RP2 のリセット時の通知と所有権、マルチコアでの CDC 停止を見直した。以前の実機 T16 の結果は [REPORT.md](REPORT.md) にあり、この差分に対する検証は静的解析とビルドに限る。

## 変更と責務

| ファイル（`src/machine/` 以下） | 変更内容 |
| --- | --- |
| `usb.go` | `usbUpdateConfigurationState()` に Configuration、代替 Interface、内部 Halt、Remote Wakeup の更新を集約した。`usbStopConfiguration()` は従来どおり準備フラグを下げてクラスを停止する。通常の `usbSetConfiguration()` は同じ非ゼロ構成の選択時には Remote Wakeup を保持し、構成値 0 または変更時には解除する。EP 解放に失敗した場合は論理構成を 0 にして Interface と Halt を初期化し、Remote Wakeup を保持して失敗を返す。要求の検証、EP の解放と再初期化、クラス再開、ZLP の経路も維持した。 |
| `machine_rp2_usb.go` | 非 EP0 の IN/OUT 無効化を RP2040 と RP2350 で共有した。Bus Reset 時は Enable だけを落とし、バッファ制御と PID の初期化を共有の `initEndpoint()` で行う。RP2 の SETUP ディスパッチにアドレス・構成状態の確認を加えた。 |
| `machine_rp2040_usb.go` | Bus Reset を優先し、クラス停止、論理構成破棄、非 EP0 無効化、保留済み完了通知の消去を行う。SETUP 通知を保持し、既存の条件付き E5 回避とアドレス・EP0 の基本処理を行う。 |
| `machine_rp2350_usb.go` | 同じリセット優先順と論理・EP の共通処理を適用した。IRQ、レジスタ、アドレス・EP0 の基本処理は RP2350 側に置いた。 |
| `machine_ra4m1_usb.go` | Bus Reset 時の論理フィールドへの代入を共通処理に置き換えた。パイプの NAK、FIFO 選択解除、パイプ設定消去、EP0 および IRQ のハードウェア制御は従来の経路を維持した。 |

Bus Reset は `usbStopConfiguration()` と `usbUpdateConfigurationState(0, true)` を使う。USB 要求としての `usbSetConfiguration()` や通常の `usbDeinitEndpoints` フックには入らない。

## SETUP と完了通知

- RP2 の IRQ 入口で BUS_RESET が見えたら、SETUP や転送完了に先行してリセット処理を行う。`SIE_STATUS` の W1C は BUS_RESET のみ。SETUP 専用 DPRAM と `SETUP_REC` は保持するため、IRQ の復帰後に保留 SETUP を通常の経路で処理できる。SETUP 処理中に検出できた BUS_RESET についても、転送完了の配送前に IRQ から戻して次のリセット処理を優先する。 [RP2040 §4.1.2.8.1、§4.1.4][rp2040] · [RP2350 §12.7.3.8.1][rp2350]
- SETUP ラッチにはリセット前後の時系列がない。残った旧要求による旧構成の再開を抑えるため、アドレス 0 での `SET_CONFIGURATION` と、未構成時のインターフェース宛てクラス要求（CDC を含む）を受理しない。通常の `GET_DESCRIPTOR` と `SET_ADDRESS` は処理する。宛先別 `GET_STATUS` や Halt の仕様はこの分岐で変更していない。 [USB 2.0 §5.3.1、§9.1.1、§9.4.7][usb]
- リセット IRQ では既にラッチされた完了状態を W1C で破棄する。未構成時のデータ EP 完了はコールバックや OUT の再アームに渡さない。再構成を開始し得る SETUP を処理する直前にも古い非 EP0 の完了を消去する。これによりクラス再開後に、旧 IN 完了を新しい TX の完了として届ける経路を抑える。リセット後に受理する SETUP は専用の `SETUP_REC` で通知される。 [RP2040 §4.1.4 BUFF_STATUS・INTS][rp2040]

## DPRAM の所有権

RP2 の Bus Reset ハンドラは非 EP0 のバッファ制御やバッファ内容を書き換えない。EP 制御ワードの Enable だけを落とし、ハードウェアが参照し得るバッファアドレスと EP 種別を保持する。無効化によって新規のデータ EP 転送を止められるが、Enable のクリアを進行中の転送の完了通知として扱うことはできない。RP2040 B0/B1 の E2 に抵触する `EP_ABORT` は使わない。RP2040 の E5 回避は従来の D+ pull-up 条件で実行する。RP2350 はデータシートで E2/E5 が修正済みとされている。 [RP2040 §4.1.2.7.1、§4.1.4 EP_ABORT_DONE、付録 B.5.1・B.5.4][rp2040] · [RP2350 §12.7.2.1、§12.7.3.7.1][rp2350]

リセット後の再初期化は、新アドレスで通信が成立し、`SET_CONFIGURATION` の SETUP を受け取った時点まで遅らせる。無効化後にデータ EP は新しいトランザクションを開始できず、同じ USB バス上で旧トランザクションと新しい SETUP は同時に進行できない。そこで、再利用する EP の方向別のバッファ制御を Enable を立てる前にクリアし、既存の方向別 PID 初期値を設定する。OUT は長さを設定してから AVAIL を立てる。再選択時に既に有効だった OUT の既存設定手順と、EP0 固有のバッファ初期化は維持した。構成されない EP は無効のままであり、物理ワードの残値はリセット直後の初期化完了条件に含めない。 [RP2040 §4.1.2.7.1–4][rp2040] · [USB 2.0 §8.5.3、§9.4.6–7][usb]

## `tasks` と `cores` の静的確認

### 実装前の前提

- RP2040/RP2350 の標準起動では、core 0 の初期化で `initStdio()` → `machine.InitSerial()` → `initUSB()` と進み、実行コアの NVIC で USB IRQ を有効化する。`cores` は初期化の完了後に core 1 のスケジューラを開始する。core 1 の起動経路では SIO FIFO IRQ を有効にするが USB IRQ は有効にしない。構成や SETUP の処理は通常 core 0 の USB IRQ に属する。IRQ の手動再登録などを行うアプリはこの設定の範囲外。 [RP2 ランタイム][rp2-runtime] · [cores の起動順][cores-runtime] · [RP2040 の NVIC][nvic2040] · [RP2350 の NVIC][nvic2350]
- `tasks` では CDC を呼ぶ goroutine と USB IRQ が同じコアにいる。`cores` ではコア固定していない goroutine がどちらのコアでも実行できる。CDC の `txLock` は `cores` の goroutine 間で TX リングの producer を直列化し、IRQ からの書き込みは既存仕様でこのロックを迂回する。 `lifecycleLock` は現在のコアの割り込みマスクとアトミック CAS を組み合わせ、`running`、TX の投入・完了、RX の保留・再アーム、クラス停止・再開を直列化する。これは他コアの IRQ を止める処理でも DPRAM のハードウェア所有権の確認でもない。 [CDC TX ロック][txlock] · [CDC ライフサイクル][cdc-lock] · [CDC RX][cdc-rx]
- 構成値、代替設定、Remote Wakeup、Halt、`InitEndpointComplete` は既存の通常変数。RP2 の標準 CDC データ経路はこれらを別コアで参照して送受信の可否を決める代わりに、ライフサイクルロック内の `running` を使う。CDC のライン状態の平文アクセス、独自クラスや低レベル API による直接の DPRAM/PID 操作、外部コードからの準備フラグの同時参照には、従来から汎用のコア間同期がない。 [USB 構成の変数][usb-state] · [CDC 読み書きと設定][cdc-lock] · [CDC ライン状態の更新][cdc-stop]

### 実装後の競合とロック順

| 経路 | 静的判断 |
| --- | --- |
| 別コアの CDC TX 投入・RX 再アームとリセット | `usbStopConfiguration()` の CDC 停止は、進行中の `kickTx()` や `releaseRx()` がライフサイクルロックを解放してから `running=false` にする。停止後、別コアが同じロックに入っても、CDC は EP を再アームしない。停止は旧 `inflight`、ZLP 状態、保留 RX、TX pump の状態をクリアし、リング内データを保持する。 |
| DPRAM、PID、構成状態の更新 | Bus Reset が書く非 EP0 ハードウェア状態は Enable ビットに限定される。旧転送停止後の SETUP 経路で RP2 がバッファ制御と PID を初期化し、それから `usbStartConfiguration()` の CDC ハンドラがロック内で `running=true` を公開する。標準 CDC の別コア操作はこの再開点を経由する。構成値と準備フラグに新しい別コア読取経路は加えていない。 |
| デッドロックと割り込み | Bus Reset で CDC 停止ロックを取得する機会は RP2350 にも増える。標準 CDC の critical section はローカル IRQ をマスクしているので同一コアの USB IRQ は保持中に割り込めない。別コアの保持区間は通常のバッファ処理で、完了 IRQ を待ちながらロックを持つ経路はない。リセットは `txLock` やスケジューラロックを取得せず、既存のクラス停止ロックを解放してから E5 の待ちに入る。新しいロック順やバリアは追加していない。 |
| 旧 IRQ 完了と新しい CDC TX | リセット通知の処理前には、新しい CDC 送信が別コアから投入される余地がある。停止ハンドラは投入と直列化してから状態を無効化する。旧データ完了は停止後または再構成直前に破棄し、`inflight` が新しい送信に切り替わった後の完了として配送しない。 |

上記の結論は既存の CDC ハンドラと通常起動を対象とする。`cores` でソフトウェアから同時に低レベル EP API を呼ぶときの互換性全体や、実行時のタイミングを保証する検証ではない。 [CDC ロックと TX 実装][cdc-lock] · [CDC 停止・再開][cdc-stop]

## ビルド結果

ローカルの Windows amd64 用 TinyGo `0.46.0-dev-019d4561`、Go 1.27.1、LLVM 22.1.4 を使用した。 `TINYGOROOT` を作業ツリー `~/work/tinygo` に指定し、全件を `build -target=<target> -scheduler=<scheduler> -serial=usb -o <一時ELF> examples/echo` で実行。UNO R4 WiFi も USB を明示した。変更した Go ファイルの `gofmt` と `git diff --check` を確認した。

| ボード | target | scheduler | 結果 |
| --- | --- | --- | --- |
| Pico | `pico` | `tasks` | PASS |
| Pico | `pico` | `cores` | PASS |
| Pico2 | `pico2` | `tasks` | PASS |
| Pico2 | `pico2` | `cores` | PASS |
| UNO R4 WiFi | `arduino-uno-r4-wifi` | `tasks` | PASS |

## 未解決事項

- **この見直しに伴う限界:** 通知ラッチから SETUP の世代を厳密に復元することはできない。今回拒否するのはアドレス 0 の構成設定と、未構成時のインターフェース宛てクラス要求。保持した他の SETUP と新旧の厳密な区別、IRQ がリセット回復時間を超えて遅れたときの列挙、並行転送中の応答は実機で未確認。
- **既存の問題:** EP0 の継続送信と STALL の初期化、制御 OUT 待ち中に発生したリセットの扱い、`GET_STATUS` の宛先別 Halt 判定、EP 完了コールバック配列の上限、直接 EP API／CDC ライン状態／準備フラグに対する汎用のコア間同期は今回の対象外。CDC リング内データの保持も既存の方針。
- 前回 T16 の「アドレス 0 でのバッファ制御のゼロ化」は、この版にそのまま当てはまらない。確認点はリセット直後の非 EP0 の無効化と、再利用前のバッファ・PID 初期化に分かれる。実機試験と反復試験は未実施。

[rp2040]: https://datasheets.raspberrypi.com/rp2040/rp2040-datasheet.pdf
[rp2350]: https://datasheets.raspberrypi.com/rp2350/rp2350-datasheet.pdf
[usb]: https://www.usb.org/document-library/usb-20-specification
[rp2-runtime]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/runtime/runtime_rp2.go#L281-L303
[cores-runtime]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/runtime/scheduler_cores.go#L62-L101
[nvic2040]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/machine_rp2_2040.go#L198-L216
[nvic2350]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/machine_rp2_2350.go#L180-L205
[txlock]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/usb/cdc/usbcdc_txlock_cores.go
[cdc-lock]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/usb/cdc/usbcdc.go#L120-L186
[cdc-rx]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/usb/cdc/usbcdc.go#L260-L308
[cdc-stop]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/usb/cdc/usbcdc.go#L311-L386
[usb-state]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/usb.go#L115-L123

## 追加静的レビュー

比較対象はベース `019d456185ba701871ec2015ed868f3559ebfe3d` と現差分の RP2040/RP2350。RP2040 単独の修正段階でも、通常 IRQ の BUFF_STATUS 読み出しは EP0 継続送信より後だった。以下は [REVIEW.md](REVIEW.md) と本書の所有権・IRQ モデルを使った差分の判定であり、再現試験は行っていない。

### 1. BUFF_STATUS の取得・消去を前倒しした影響

**新たな回帰の可能性がある。** 修正前は `sendOnEP0DATADONE.offset > 0` なら次の EP0 IN データを準備し、その後 `BUFF_STATUS` を読み、W1C し、データ EP のコールバックを配送した。修正後は読出し・W1C・未構成時のマスクを先に実行し、スナップショットが非ゼロなら継続送信する。非ゼロ判定には EP0 IN 完了を示す bit 0 の確認がなく、構成済み状態では非 EP0 の完了だけでも継続送信に入る。未構成時のマスクも EP0 IN と OUT の両方を残す。該当箇所は現差分の `machine_rp2040_usb.go:89–113`、`machine_rp2350_usb.go:99–123`、`machine_rp2_usb.go:118–132,193–212`。 [修正前の RP2040 IRQ][ep0-before-2040] · [修正前の RP2350 IRQ][ep0-before-2350] · [RP2040 §4.1.4 BUFF_STATUS][rp2040]

回帰を説明する条件は、構成済みの状態で EP0 IN の応答が 3 パケット以上（64 B の場合は応答長 129 B 以上）になり、ホストが別 EP のトランザクションを間に挟む場合。例えば、第 1 パケットの EP0 IN 完了で IRQ に入り、別 EP の完了が **新しい早い読み出しの後、旧実装なら同じ IRQ の遅い読み出しに入っていた時点**で立つ。旧実装なら、その別 EP 完了を同じ IRQ でまとめて処理する。新実装では第 2 パケットを準備した後、別 EP の保留完了で IRQ に再進入し得る。第 2 パケットがまだ ACK されておらず、継続オフセットも残っていれば、第 3 パケットを同じ EP0 IN バッファに書き込み、未完了データと PID を上書きし得る。`sendViaEPIn()` は当該バッファが利用可能かを検証せず、先にデータをコピーして制御ワードを書き込む。この時系列は実機で未確認だが、長い HID レポート記述子や独自の制御 IN 応答では検討が必要。 [RP2040 §4.1.2.7.1、§4.1.2.8.2][rp2040] · [USB 2.0 §5.5、§8.5.3][usb]

**既存の問題との区別。** 別 EP の完了だけで継続できること自体は既存の欠陥で、旧実装でも遅い読み出しの後に別 EP の完了が立てば同種の上書きが起こり得る。今回の変更は、以前は一つの IRQ にまとまり得た完了を別 IRQ に分ける区間を増やす。反対に、第 2 パケットの EP0 IN 完了が旧実装の遅いスナップショットまでに発生した場合、同じ EP0 IN ビットにまとまって一度の W1C で消える余地があった。先に旧完了を W1C する新順序は、その後の正当な EP0 IN 完了を別通知として残せる。スナップショット外の別 EP 完了ビットは W1C の対象外で、通常は次の IRQ に持ち越されるため、前倒し自体がその完了を失わせるわけではない。設計上は、前倒しを戻すだけでは両方の問題が残る。EP0 IN 完了だけを次のパケットの根拠とし、進行中の EP0 IN バッファを再投入しない条件が必要。

### 2. OUT の Enable、長さ、AVAILABLE

| 条件 | 修正前 | 修正後 | 判定 |
| --- | --- | --- | --- |
| 対象 OUT が無効 | Enable → 長さ（AVAIL=0、FULL=0）→ AVAIL | バッファ制御 0 → Enable → 長さ（AVAIL=0、FULL=0）→ AVAIL | 前の AVAIL/FULL/STALL を Enable の前に消すため、静止済みの EP で旧バッファを公開する区間を縮める。Enable から長さを書き込むまで AVAIL=0 がハードウェアに見えていれば、コントローラはそのバッファを新規転送に使えない。 |
| 対象 OUT が既に有効 | Enable → 長さ → AVAIL | 同じ | 同一構成の再設定などで AVAIL=1 のバッファを CPU が上書きし得る。先行する `usbStopConfiguration()` はクラス側を停止する処理で、ハードウェア所有権の返却確認ではない。RP2 は通常の SET_CONFIGURATION でデータ EP 解放フックを登録していない。この危険は今回追加されたものではない。 |

現差分の `machine_rp2_usb.go:82–98` は長さ書き込みと AVAIL 設定を分離する従来の順序を維持している。RP2040 §4.1.2.7.1 と RP2350 §12.7.3.7.1 は、異なるクロックでのアクセスについて、バッファ情報を書いた後に **少なくとも 1 USB クロック**を確保してから AVAIL を立てるよう記載する。`buf.Set(...)` に続く `buf.SetBits(...)` は別の揮発性アクセスだが、ソースだけではデータシートが要求する最小間隔を全クロック構成で保証できない。この間隔の問題も修正前と共通である。結論として、静止済みの無効 EP では追加ゼロ書き込みによる新しい所有権違反は確認できず、全経路での安全性を証明するには、既存の有効 EP の静止条件とクロック間隔の両方を別途確認する必要がある。 [RP2040 §4.1.2.7.1–4、§4.1.2.8.3][rp2040] · [RP2350 §12.7.3.7.1–4、§12.7.3.8.3][rp2350] · [従来の OUT 初期化][out-before]

### 3. handleRP2Setup の要求受付と互換性

修正前は標準要求を `handleStandardSetup()` に渡し、非標準要求を登録された `usbSetupHandler[wIndex]` に渡していた。修正後の `machine_rp2_usb.go:31–44` は、アドレス 0 の標準 `SET_CONFIGURATION` と、`InitEndpointComplete=false` のインターフェース宛てクラス要求を STALL にする。その他のディスパッチ条件は同じ。

| 経路 | 影響と USB 仕様との関係 |
| --- | --- |
| 標準列挙 | `GET_DESCRIPTOR`、`SET_ADDRESS`、非ゼロアドレスでの有効な `SET_CONFIGURATION` は従来のハンドラを通る。USB 2.0 §9.4.7 は Default 状態の `SET_CONFIGURATION` の動作を未規定としており、STALL は通常列挙に必要な要求を拒否しない。Address / Configured 状態の構成値 0 の処理も維持される。 [USB 2.0 §9.1.1、§9.4.3、§9.4.6–7][usb] |
| CDC ACM | 構成後の `SET_LINE_CODING`、`GET_LINE_CODING`、`SET_CONTROL_LINE_STATE` は従来どおり。構成前、構成解除後および再構成までの間にこれらを送るホスト実装では、従来ハンドラに到達した要求が STALL になる。CDC 機能を構成後に利用する通常の経路に差は確認できない。 [TinyGo CDC SETUP][cdc-stop] · [CDC ACM の要求形式][cdc-acm] |
| HID | `GET_DESCRIPTOR(HID Report)` はインターフェース宛てでも標準要求として処理され、今回のクラス要求フィルタの対象外。構成後の `SET_IDLE` 等は従来どおり実装済みのハンドラへ渡る。標準 HID ハンドラは `SET_IDLE` のみを受理し、ジョイスティック等は独自ハンドラも登録できる。構成前に `SET_IDLE` や独自の HID クラス要求を送る場合に発生する STALL は新しい互換性差。構成後に行う通常のクラス初期化には影響しない。 [HID 1.11 §7.1.1、§7.2][hid-spec] · [TinyGo HID ハンドラ][hid-handler] |
| 独自クラス・診断 | 未構成中にインターフェース宛ての **Class** 要求を独自初期化に利用する機器は、従来ハンドラまで届いた要求に STALL を返す。これが新しい動作差。該当プロトコルのクラス仕様がその状態での応答を要求する場合、共通フィルタでは適合できない。EP0 自体は未構成でも応答でき、USB 2.0 §5.3.1 の制限は非 EP0 に関するため、そこだけを根拠にすべての Class 要求の拒否を必須とは扱えない。Vendor type の要求（T16 の診断を含む）および device/endpoint recipient の Class 要求は、従来の `wIndex` と登録条件で処理される。 [USB 2.0 §5.3.1、§5.5.1、§9.1.1.5、§9.3](https://www.usb.org/document-library/usb-20-specification) |

**判定。** 新たに指摘すべき点は、前倒しした BUFF_STATUS のスナップショットと EP0 IN 完了を見ない継続処理が組み合わさることによる回帰の可能性、および未構成時のインターフェース宛て Class 要求の受付範囲が狭くなったこと。OUT の所有権については、静止済みの無効 EP に対する初期化は改善している。有効 EP の再設定と USB クロック間隔の未検証は既存の課題。

[ep0-before-2040]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/machine_rp2040_usb.go#L89-L128
[ep0-before-2350]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/machine_rp2350_usb.go#L93-L130
[out-before]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/machine_rp2_usb.go#L47-L63
[cdc-acm]: https://renesas.github.io/fsp/group___u_s_b___p_c_d_c.html
[hid-spec]: https://www.usb.org/sites/default/files/hid1_11.pdf
[hid-handler]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/usb/hid/hid.go#L88-L95

## 追加レビューを受けた修正

`machine_rp2040_usb.go:72–113` と `machine_rp2350_usb.go:82–123` で、EP0 IN の継続送信を `BUFF_STATUS` の取得値に **EP0 IN（bit 0）があり、継続データが残っている場合**に限定した。ビットの定義は `machine_rp2_usb.go:12–16` に共有した。通常の完了処理は、先に `BUFF_STATUS` を取得してその値を W1C し、その後に継続データを投入する順序を維持している。

### EP0 IN 完了とバッファ再投入

| 通知・時系列 | 静的確認 |
| --- | --- |
| 非 EP0 または EP0 OUT の完了だけ | bit 0 が 0 なので、継続オフセットが残っていても EP0 IN のバッファ・PID・オフセットを書き換えない。追加レビューで示した、他 EP の完了による次パケットの上書きを防ぐ。 |
| 現在の EP0 IN パケットが完了 | EP0 は `EP0_INT_1BUF` の単一バッファ動作。IN では ACK を受けたパケットの完了を根拠に次の 1 パケットだけを投入する。先に完了を消費するので、同じ通知で次のパケットも進める経路がない。 |
| スナップショットの後に別の EP が完了 | 読み出した値だけを W1C する。取得時に立っていなかったビットは消去されず、次の IRQ で処理される。 |
| 継続パケットの EP0 IN 完了 | 前の bit 0 の W1C は継続パケットの投入より先に済んでいる。単一バッファで次のパケットは投入前に完了できないため、古い W1C に次の正当な bit 0 が吸収されない。 |
| 新しい SETUP と前の EP0 IN 完了が同時に保留 | 新しい制御転送は前の転送を打ち切るため、SETUP ハンドラが新しい IN 応答を投入する前に、旧 EP0 IN の bit 0 だけを W1C する。旧通知が新しい応答を誤って進める経路を防ぎ、新しい応答の完了はこの W1C より後に発生する。他 EP と EP0 OUT のビットはこの書き込みの対象外。 |

以上は、標準の RP2 IRQ 経路と単一バッファによる継続送信についての静的確認。既存の EP0 固有の問題、Bus Reset により中断された転送や、低レベル API から同じ EP0 バッファに直接書き込む経路全体は、この確認の範囲外。OUT の所有権と AVAILABLE の設定間隔は変更していない。 [RP2040 §4.1.2.8.2、§4.1.4 BUFF_STATUS][rp2040] · [RP2350 §12.7.3.8.2][rp2350] · [USB 2.0 §8.5.3][usb]

### SETUP 受付の絞り込み

`machine_rp2_usb.go:34–43` から、未構成時にインターフェース宛てクラス要求を一律拒否する条件を削除した。CDC・HID・独自クラスの要求は、既存の `wIndex` と登録ハンドラに従って配送され、受理の可否は各ハンドラが決める。残した制限は、アドレス 0 での標準 `SET_CONFIGURATION` の拒否だけ。リセット後に残っていたその要求で旧構成を再開することを抑え、Default 状態での同要求の動作は USB 2.0 §9.4.7 でも未規定。 `SETUP_REC` は Bus Reset 時に消さないため、保留 SETUP の新旧を厳密に区別できないという既存の限界は残る。例えば旧 CDC `SET_LINE_CODING` が残っていた場合、既存のデータ待ちへ入る余地がある。今回の修正では要求の世代管理や CDC のデータ待ちは変更していない。 [USB 2.0 §9.4.7][usb] · [CDC の SETUP 処理][cdc-stop]

### 再ビルド結果

`TINYGOROOT` を修正済み作業ツリーに指定し、既存の Windows 版 TinyGo `0.46.0-dev-019d4561`（Go 1.27.1、LLVM 22.1.4）で `tinygo build -target=<target> -scheduler=<scheduler> -serial=usb -o <一時ELF> examples/echo` を実行した。両 IRQ の bit 0 条件と W1C の順序をソースで照合し、変更ファイルの整形と `git diff --check` も確認した。実機試験は未実施。

| ボード | target | scheduler | 結果 |
| --- | --- | --- | --- |
| Pico | `pico` | `tasks` | PASS |
| Pico | `pico` | `cores` | PASS |
| Pico 2 | `pico2` | `tasks` | PASS |
| Pico 2 | `pico2` | `cores` | PASS |

## EP0 継続状態の明示的な破棄

追加変更は RP2 の 3 ファイル。`machine_rp2_usb.go:26` に内部関数 `discardEP0Continuation()` を追加し、`sendOnEP0DATADONE.offset = 0` と `sendOnEP0DATADONE.data = nil` を設定する。`pid` フィールドと EP0 のハードウェア初期化には触れない。

| 呼び出し箇所 | 今回の差分の静的確認 |
| --- | --- |
| RP2040 `machine_rp2040_usb.go:142`、RP2350 `machine_rp2350_usb.go:73` | BUS_RESET の W1C 後に継続状態を破棄する。リセット優先の早期リターンまで旧オフセットやデータを再設定する処理はない。リセット前の継続データを次の IRQ から参照できなくなる。 |
| RP2040 `machine_rp2040_usb.go:82`、RP2350 `machine_rp2350_usb.go:93` | SETUP の旧 EP0 IN 完了を W1C した直後、`handleRP2Setup()` の呼び出し前に継続状態を破棄する。ハンドラが長い EP0 IN 応答を送れば、その応答のオフセットとデータを設定する。短い応答や応答なし、STALL の場合は旧オフセットが復活せず、旧データの継続送信は起きない。 |

共通関数はソフトウェア状態への 2 代入のみを行う。同じ USB IRQ が SETUP と完了を順に処理する既存モデルの下で、旧オフセットと旧データが新規制御転送に持ち越されないことを確認した。`BUFF_STATUS` は従来どおり取得した値を W1C してから継続送信し、bit 0（EP0 IN 完了）と非ゼロのオフセットを条件とする。SETUP と Bus Reset での既存のレジスタ書き込み順は維持した。この静的確認は継続状態の寿命を対象とし、Bus Reset と SETUP の到着順の判別や EP0 ハードウェアの残課題には及ばない。

### ビルド確認

`TINYGOROOT` を作業ツリーに設定し、既存の TinyGo `0.46.0-dev-019d4561`（Go 1.27.1、LLVM 22.1.4）で `build -target=<target> -scheduler=<scheduler> -serial=usb -o <一時ELF> examples/echo` を実行した。

| ボード | target | scheduler | 結果 |
| --- | --- | --- | --- |
| Pico | `pico` | `tasks` | PASS |
| Pico | `pico` | `cores` | PASS |
| Pico 2 | `pico2` | `tasks` | PASS |
| Pico 2 | `pico2` | `cores` | PASS |

`git diff --check` は成功。実機試験は未実施。

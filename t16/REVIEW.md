# T16 RP2040 Bus Reset 修正の静的レビュー

対象は TinyGo の `fix/rp2040-usb-bus-reset`、ベース `019d456185ba701871ec2015ed868f3559ebfe3d`、作業ツリーの `src/machine/machine_rp2040_usb.go`（blob `44dcd5473e0b0d8c9028b8051da6c7032aa5d569`）。ファイル名の起点は `src/machine/`。T16 はアドレス 0 での構成初期化と再構成後の通信を確認している。以下の IRQ 競合と DPRAM 所有権は、その単発試験からは判定できない。 [REPORT.md](REPORT.md) · [ANALYSIS.md](ANALYSIS.md)

## 1. BUS_RESET と SETUP_REC の同時クリア

**結論。正当なリセット後 SETUP を消す可能性がある。** `machine_rp2040_usb.go:64–75,137–140` は `INTS` に BUS_RESET があるとリセット処理を優先し、`SIE_STATUS.Set(BUS_RESET | SETUP_REC)` で両方のラッチを消して IRQ から戻る。RP2040 では SETUP の 8 バイトを専用 DPRAM に保存し、ACK した後に `SETUP_REC` を立てる。書き込み 1 で消えるこのビットには、Bus Reset の前後を識別する情報がない。 [RP2040 データシート §4.1.2.8.1、§4.1.4 SIE_STATUS・INTS][rp2040]

通常は、リセット検出からホストが最初の要求を出すまでに IRQ を処理できる。USB 2.0 はリセット解除後に最低 10 ms の回復時間を設けるが、CPU の割り込み応答時間は保証しない。例えば、既にアドレス 0 の状態で再度リセットを受け、割り込みが回復時間を超えてマスクされていれば、ハードウェアが ACK 済みの新しい SETUP と古い BUS_RESET が同時に見え得る。また、`INTS` 読み出し時に SETUP が未検出でも、W1C 書き込み前に到着すれば消去対象になる。DPRAM に要求バイトが残っても、通知がなければ標準要求処理には渡らない。この場合、ホストの再試行や再列挙に依存する。 [USB 2.0 §7.1.7.5、図7-29、§9.2.6.2][usb] · [RP2040 データシート §4.1.2.8.1][rp2040]

**推奨。** BUS_RESET の W1C と SETUP の破棄判断を分ける。リセットがまだ有効で新しい SETUP を受信できないと確認できる区間でのみ、旧 SETUP を消す。リセット解除後、または時系列を確定できない場合は、保留 SETUP を無条件に消さず、Default 状態の確立後に IRQ 状態を再取得し、通常の SETUP 経路で扱う。旧要求の可能性が残る場合は、その時点の USB 状態で要求が有効かも検証する。二つのラッチだけでは厳密な前後判別はできず、初回スナップショットの `SETUP_REQ` を条件に加えるだけでも W1C までの競合は防げない。

## 2. EP 無効化と DPRAM 所有権

**結論。USB コントローラがリセット状態で転送を停止している間は、非 EP0 を無効化してからバッファをクリアする順序は妥当。Enable=0 の書き込みだけを根拠に、実行中の転送が終了したとは判断できない。** `machine_rp2040_usb.go:140–157` は `usbStopConfiguration()` でクラスの転送処理を停止し、全非 EP0 の両方向の EP 制御をゼロにした後、バッファ制御と PID 管理をクリアする。DPRAM は CPU と USB が非同期でアクセスし、`AVAILABLE=1` はハードウェアがバッファを所有していることを示す。データシートは Enable のクリアを所有権返却の完了通知として定義していない。二つのループに分けたことで書き込み順は明確になるが、完了確認の代わりにはならない。 [RP2040 データシート §4.1.2.7.1、§4.1.2.7.3–4、§4.1.4 EP_ABORT_DONE][rp2040]

RP2040 B0/B1 の E2 では `EP_ABORT` を使うと全 EP が NAK を返し続ける場合がある。現差分はこの経路を使わず、E5 の既存回避処理も維持している。ただし DPRAM のゼロ書き込みは E5 の SE0 終了待ちより前に行われ、IRQ 内に「まだリセット中」または「旧転送が静止済み」の確認はない。IRQ が遅延して有効なバス通信との重なりを排除できない場合、現差分から無条件の安全性は証明できない。`BUFF_STATUS.Set(Get())` も観測した完了ビットを一度消す処理であり、別の完了が生じ得る状況での静止確認には使えない。現在の RP2 の `initEndpoint()` は単一バッファ設定なので、二重バッファで完了ビットが再び立つケースは T16 の構成には該当しない。 [RP2040 データシート §4.1.4 BUFF_STATUS・EP_ABORT、付録 B.5.1 と B.5.4][rp2040] · [RP2 EP 初期化][rp2]

**推奨。** リセット経路での DPRAM クリアには、USB が転送を停止している区間を前提として明示する。停止を確認できない経路では EP の無効化までにとどめ、旧転送が静止した後、再構成で EP を有効化する前にバッファを初期化する。動作中の EP を解放する処理に流用するなら、対応するリビジョンで `EP_ABORT_DONE` 等による有界の停止確認が必要。B0/B1 には E2 に従い `EP_ABORT` を使わない。クラス停止は CDC のソフトウェアからの再アームを抑止するが、ハードウェア所有権の確認とは別である。 [CDC 停止と再開][cdc] · [RP2040 データシート §4.1.4、付録 B.5.1][rp2040]

## 3. 配列添字と物理 EP

**結論。差分の添字は正しい。** `machine_rp2_usb.go:230–259` の `EPxControl`、`EPxBufferControl` と方向別 PID 配列はそれぞれ長さ 16。EP 制御は添字 0 の 8 バイトが SETUP 専用で、EP 制御として使うのは添字 1–15。バッファ制御には EP0 も存在するが、現差分は両配列とも添字 1 から処理するため EP0 と SETUP 領域を温存する。物理 EP 番号 `n` の制御ワードは IN/OUT が `8n` / `8n+4`、バッファ制御は `0x80+8n` / `0x84+8n`。EP アドレスの bit 7 は方向を表し、添字には入らない。T16 の `0x81` は EP1 IN、`0x82` と `0x02` は同じ EP2 の IN と OUT。共有の `PhysicalEndpoint()` は恒等写像。 [RP2 配列定義][rp2-layout] · [物理 EP の対応][physical] · [RP2040 データシート §4.1.2.7.2–4][rp2040]

`BUFF_STATUS` のビット番号は IN が `2n`、OUT が `2n+1` で、配列添字とは別。既存 IRQ の RX/TX コールバック配列は `NumberOfUSBEndpoints=8` だが、完了ビットの走査は 16 EP 分を対象とする。EP8–15 のビットが予期せず立てば、既存のコールバック参照に範囲外アクセスの余地がある。今回の初期化ループはコールバック配列に触れないため、この問題を追加していない。ハードウェアのリセット処理には 16 スロットの範囲を、ソフトウェアのコールバック配送にはその配列範囲を使うのが妥当。 [RP2040 IRQ の転送完了処理](https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/machine_rp2040_usb.go#L89-L128) · [コールバック配列](https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/usb.go#L151-L158) · [RP2040 データシート §4.1.4 BUFF_STATUS][rp2040]

## 4. RP2350 と RA4M1 への適用範囲

| 対象 | 根拠と結論 |
| --- | --- |
| RP2350 | `machine_rp2350_usb.go:67–141` は SETUP と転送完了を先に処理し、BUS_RESET では W1C、アドレス 0、EP0 初期化だけを実施する。旧構成、準備フラグ、Halt、クラス転送状態および非 EP0 の制御ワードの解除がコードにないため、RP2040 修正前と同種の欠落がある。DPRAM のレイアウトと PID 管理は共有済みで、静止条件を満たした非 EP0 の解除処理は共通化できる。RP2350 では E2/E5 が修正されているため、IRQ レジスタ、通知の取り扱いとエラッタ回避は各 MCU に置く。 [RP2350 リセット処理][rp2350-code] · [RP2350 データシート §12.7.2.1、§12.7.3.7–8][rp2350] |
| RA4M1 | `machine_ra4m1_usb.go:207–242,329–348` は `DVST` で Default への遷移を検出し、SETUP 処理より先に `usbBusReset()` を呼ぶ。準備フラグとクラス状態を停止し、構成値、代替設定、Remote Wakeup、Halt を初期化する。ハードウェアが Bus Reset で PID を NAK に戻すため、FIFO の選択解除が成功した場合はデータパイプの設定、マッピング、完了状態をクリアする。FIFO 選択解除が失敗した場合はパイプ設定を保持する分岐があるが、論理状態のクリアは先に済む。従って同じ初期化漏れはない。Bus Reset 時の NAK を前提とする RA4M1 経路は、通常の `usbReleaseDataPipes()` が行う NAK 設定と PBUSY 待ちとも区別する。IRQ 入口では SETUP の `VALID` を維持し、`usbProcessSetup()` が改めて確認する。 [RA4M1 IRQ とパイプ処理][ra4] · [Renesas R01UH0887 §27.2.30、§27.3.4.1][ra4-manual] |

## 5. 推奨する責務分担

| ファイル | 責務 |
| --- | --- |
| `usb.go` | 構成の論理状態を管理する。既存の `usbStopConfiguration()` は準備フラグを下ろし、クラス停止ハンドラを一度だけ呼ぶために使う。この関数は有効構成から同じ構成への再設定でも呼ばれるため、無条件の構成値クリアや Remote Wakeup 解除を追加しない。重複する代入は、構成値・代替設定・内部 Halt と、呼び出し側が指定する Remote Wakeup の解除を反映する **一つの内部処理**に集約できる。Bus Reset は構成 0 と Remote Wakeup 解除を指定する。`usbSetConfiguration()` の成功経路は、旧値との比較による現在の解除条件（0 または構成値変更）を保ち、解放失敗時は現行の失敗処理を保つ。標準要求の検証、`usbDeinitEndpoints`、再開、EP0 の ZLP は `usbSetConfiguration()` の責務とする。 [既存の停止・開始と SET_CONFIGURATION][lifecycle] |
| `machine_rp2_usb.go` | RP2040 / RP2350 共通の物理 EP インデックス、非 EP0 の制御ワード、バッファ制御、PID 状態を扱う。両 MCU で使う場合に限り、各 MCU が静止を保証した後の DPRAM/PID 操作を一か所にまとめる。通常の `SET_CONFIGURATION` から常時呼ばれる `usbDeinitEndpoints` に、リセット時専用の所有権前提を持つ処理をそのまま登録しない。 [RP2 の EP、DPRAM 定義][rp2] · [既存のデータ EP 解放フック][lifecycle] |
| MCU 固有ファイル | Bus Reset の検出、IRQ の優先順位、保留通知の世代、コントローラ固有の静止化、アドレスと EP0 のハードウェア操作を扱う。RP2040 の E2/E5、RP2350 のレジスタ、RA4M1 の FIFO とパイプの扱いはここに置く。各リセット経路から既存のクラス停止と共通の論理状態更新を呼ぶ。 [RP2040 データシート][rp2040] · [RP2350 データシート][rp2350] · [RA4M1 リセット経路][ra4] |

`usbSetConfiguration()` を擬似 SETUP で呼ぶ方式は、要求応答の ZLP と MCU 固有の通常解放手順まで Bus Reset に持ち込む。共通化は、既存のクラス停止と論理フィールドの更新に絞る。構成状態を記録する一か所の処理があれば、別のライフサイクルやリセット用フックを追加する必要はない。

[rp2040]: https://datasheets.raspberrypi.com/rp2040/rp2040-datasheet.pdf
[rp2350]: https://datasheets.raspberrypi.com/rp2350/rp2350-datasheet.pdf
[usb]: https://www.usb.org/document-library/usb-20-specification
[ra4-manual]: https://files.waveshare.com/wiki/RA4M1-Zero/Reference_manual-ra4m1.pdf
[rp2]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/machine_rp2_usb.go#L22-L78
[rp2-layout]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/machine_rp2_usb.go#L230-L260
[physical]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/usb.go#L442-L444
[cdc]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/usb/cdc/usbcdc.go#L362-L387
[rp2350-code]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/machine_rp2350_usb.go#L67-L142
[ra4]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/machine_ra4m1_usb.go#L207-L353
[lifecycle]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/usb.go#L334-L390

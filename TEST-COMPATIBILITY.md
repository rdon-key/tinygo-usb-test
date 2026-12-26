# USB試験のtarget・scheduler対応

更新日：2026-12-26。T0～T16とS1/S2の19試験×5構成＝95組のうち、T15のRP2040/RP2350向け4組はRA4M1固有のpipe開放失敗注入という目的に適合しないため対象外。**残る91組のfirmwareは全件ビルド成功**した。下表の○は従来からの対応、Aは追加構成でビルド成功かつ静的な制約なし、Bはビルド成功だがボード配線・書き込み・識別等の実行条件の確認が必要、Dは試験目的上の対象外。いずれも実機PASSではない。

| 試験 | RP2040 tasks | RP2040 cores | RP2350 tasks | RP2350 cores | RA4M1 tasks |
| --- | --- | --- | --- | --- | --- |
| T0 LED制御 | ○ | A | B | B | B |
| T1 PING/PONG | ○ | ○ | B | B | B |
| T2 転送境界・CRC | ○ | ○ | B | B | B |
| T3 バースト転送 | ○ | ○ | B | B | B |
| T4 双方向通信 | ○ | ○ | B | B | B |
| T5 並行書き込み | ○ | ○ | B | B | B |
| T6 Close/Open | ○ | ○ | B | B | B |
| T7 アイドル時Detach/Attach | ○ | ○ | B | B | B |
| T8 受信中Detach/Attach | ○ | ○ | B | B | B |
| T9 送信中Detach/Attach | ○ | ○ | B | B | B |
| T10 負荷時Detach/Attach | ○ | ○ | B | B | B |
| T11 VBUS遮断・復帰 | ○ | ○ | B | B | B |
| T12 受信休止・完全性 | ○ | A | B | B | B |
| T13 Bulk OUT ZLP | ○ | A | B | B | ○ |
| T14 再構成・Reset | ○ | A | ○ | A | ○ |
| T15 構成失敗からの復旧 | D | D | D | D | ○ |
| T16 Bus Reset・CDC復旧 | ○ | ○ | ○ | ○ | ○ |
| S1 CDC受信欠落 | ○ | ○ | A | A | B |
| S2 RingBuffer競合 | A | A | A | A | B |

## 実装と判定根拠

- T0～T11：root [go.mod](go.mod)と[RP2/RA4M1ボード対応](internal/testboard/)にGPIOとコア番号の違いを集約した。RP2は従来のGP14/15/26/27とGP28、UNOは外部D2/D3/D4/D5と内蔵D13を使う。T0～T11のfirmware本体の刺激・転送・判定は維持した。T7～T10の`device/rp`直接importと`rp.SIO.CPUID.Get()`はボード対応の`Core()`へ移し、RA4M1は単一コア番号0を返す。USB `Detach()`/`Attach()`自体はTinyGoのRA4M1実装に存在する。T10の**二コア固有**の競合はUNOでは成立しないので、同ボードの結果は負荷中Detach/Attachの観測に限る。
- T0～T11のホスト：[USB ID判定](internal/hostusb/identity.go)を共有し、RP2の`2e8a:000a`とUNOの`2341:1002`を受け付ける。既存の物理port/ttyと同一デバイス再列挙のチェックを維持する。RA4M1の既定`serial=uart`ではUSB CDCが使えないため`-serial=usb`でビルドする。UNO bootloaderも`2341:1002`を使い得るのでIDだけでfirmware稼働を断定しない。Pico/Pico 2は同じVID:PIDで識別できないため、targetとfirmware SHA-256を試験記録に別途明記する。旧CSVの判定列・刺激は変更していない。
- T12：[board_pico.go](t12/firmware/board_pico.go)のbuild tagを`pico || pico2`へ広げ、[RA4M1用board定義](t12/firmware/board_ra4m1.go)にUSB CDC、状態LED、心拍を実装した。受信長・SHA-256の照合条件は同じ。元のTinyGo 0.43.0/v2との比較は、コンパイラ版の違う今回のビルドと区別する。
- S1：firmware/hostのソース変更なし。RA4M1を`-serial=usb`でビルドし、1試行ごとの再起動と元の版の記録を維持する。
- S2：[RA4M1用testPort](s2/firmware/board_ra4m1.go)にUSB CDCを接続した。RA4M1は65,536 Bの任意診断用captureを静的RAMへ置けないため、board別の`captureCapacity`を16 KiBとした。`main.go`が**全受信バイト**の件数・逐次パターン不一致数を計算する処理、試験刺激、PASS/FAILの条件は変えていない。`-detail`で返せるバイト数だけがRA4M1では小さく、切り捨て数を既存の応答形式で報告する。[ホストの診断処理](s2/host/detail.go)はcapture済み範囲だけを照合し、意図的な切り捨てを受信欠落と誤判定しない。[単体試験](s2/host/detail_test.go)で確認した。
- T13は既存の`pico || pico2` build tagで全RP2組をビルドできた。T14はRP2のcoresもビルドでき、T15はRA4M1の1組のみ、T16は既存の5組を確認した。これらのUSB制御コードは変更していない。

RP2350のBは外部LEDとGP28心拍の配線、Pico 2 BOOTSELの実mountpoint、USB権限を確認する条件を示す。RA4M1のBはD2～D5の外付けLED極性/抵抗、Arduino版bossacと実bootloader port、USB CDC ttyと物理portの識別を示す。T11の全構成はさらに対象だけを遮断する外付けハブとVBUS実測が必要。これらの機材不足は技術的な非対応理由ではない。

## 全91組のビルド記録

firmware compiler：`C:\Users\user\work\tinygo\build\tinygo.exe`、`tinygo version 0.46.0-dev-019d4561 windows/amd64`、Go 1.27.1、LLVM 22.1.4。compiler SHA-256：`c66cd7ea8af6cbc6f3c1728f5bad66c2f8249c6e76a79e5d706bcf272af985af`。`TINYGOROOT=C:\Users\user\work\tinygo`、最適化は既定値。target名はTinyGoの`targets/pico.json`、`pico2.json`、`arduino-uno-r4-wifi.json`に照合した。RA4M1はtasksのみ。T15のRP2 4組を省略した理由は上記の通り。

| 対象 | 件数 | 成功 | 失敗 |
| --- | ---: | ---: | ---: |
| `pico` tasks/cores | 36 | 36 | 0 |
| `pico2` tasks/cores | 36 | 36 | 0 |
| `arduino-uno-r4-wifi` tasks | 19 | 19 | 0 |
| **合計** | **91** | **91** | **0** |

[firmware結果JSON](build/all91-20261226-192930/results.json)に各組の作業ディレクトリ、完全なビルドコマンド、終了コード、経過時間、成果物パス・SHA-256、個別ログパスを保存した。各成功ログは同ディレクトリの`<試験>-<target>-<scheduler>.log`。既存の試験成果物とは別の`build/all91-20261226-192930/`へ出力し、上書きしていない。

LinuxホストはPiのGo 1.27.4とlibusb 1.0.28で、T0～T14、T16、S1、S2の**18/18件ビルド成功**。[host結果JSON](build/all91-20261226-192930/artifacts/host-results.json)に各コマンド、終了コード、ログと成果物SHA-256を保存した。T15ホストのPythonは[構文検査](build/all91-20261226-192930/t15-host-syntax.log)を通過した。共有USB ID判定と既存ホストの単体試験はPiで`go test ./internal/hostusb ./t0/pc ... ./t11/pc`に成功した。

修正前は54組の追加構成を試み、37成功・17失敗だった（[当時の記録](build/compatibility-20261226-191432/firmware-results.json)）。失敗原因はRA4M1の`serial=uart`既定、RP専用GPIO/コア参照、T12のboard build tag不足、S2の`testPort()`不足だった。今回の対応後に対象91組をビルドし直した。

## 残存する制約と未確認事項

- 全91組について実機への書き込み、列挙、通信、GPIO極性、試験のPASS/FAILは**未確認**。コンパイラ0.44.0または歴史的比較用0.43.0での今回の全構成ビルドも未確認。
- UNOの`2341:1002`はbootloaderとの識別を別途要する。Pi上でArduino版bossacの実パスと権限は未確認。Pico 2/UNOの物理ポート・配線も未確認。
- T10のRA4M1では二コア競合は観測できない。S2 RA4M1の任意詳細captureは16 KiBに制限される。T11の独立電源ハブ・VBUS計測器も未確認。
- ファームウェアのビルド成功はTinyGoソースとcompiler binaryの完全一致や実行時の安全性を証明しない。試験時にはcompiler版、対象、scheduler、ソース状態、firmwareハッシュを別途固定して記録する。

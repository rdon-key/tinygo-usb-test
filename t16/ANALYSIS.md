# T16 Bus Reset State Initialization Test 静的解析

TinyGo 0.44.0 の RP2040 用 Bus Reset ハンドラは、アドレスを 0 に戻して EP0 OUT を受信可能にする一方、旧 Configuration、非 EP0 のハードウェア有効ビット、エンドポイント準備フラグ、ソフトウェア上の Halt を初期化しない。再構成後に CDC の全 EP が Halt を報告した直接原因は、`GET_STATUS` が宛先 EP の状態を読まず、同じグローバルフラグを返すことにある。試験で発生させた EP0 の STALL は未対応要求に対する protocol stall であり、次の SETUP で応答を再開できる。

## 解析対象

2026-12-25 に Raspberry Pi の `/usr/local/lib/tinygo/src/machine` から取得した関連 7 ファイルを、タグ `v0.44.0` のコミット `344590c7152e620f3b5369fc289e5d91caf9649d` と SHA-256 で照合した。比較先は同日取得の `dev` コミット `019d456185ba701871ec2015ed868f3559ebfe3d`。以下のファイル名は、特記がなければ TinyGo の `src/machine/` を起点とする。実測は [REPORT.md](REPORT.md) と [CSV](results/t16-20261225T213438.356571475+0900.csv) を参照。 [v0.44.0 固定リビジョン][release] · [dev 固定リビジョン][dev]

## 1. Bus Reset 後に残る構成とエンドポイント状態

0.44.0 の `machine_rp2040_usb.go:64` の `handleUSBIRQ` は SETUP と BUFF_STATUS を処理した後、131–139 行の Bus Reset 分岐で `SIE_STATUS.BUS_RESET` を W1C で消去し、RP2040-E5 の回避処理を呼ぶ。その後の初期化は `ADDR_ENDP.Set(0)` と `initEndpoint(0, usb.ENDPOINT_TYPE_CONTROL)`。E5 の回避処理はライン状態を待ち、PHY の入力経路を一時的に切り替えて復元する。IRQ の分岐にも E5 の回避処理にも、旧構成の解除はない。起動時の `USBDevice.Configure`（同ファイル 12–51 行）は USBCTRL リセットと `_usbDPSRAM.clear()` を実行するが、Bus Reset ではこの関数を呼ばない。 [RP2040 IRQ][irq44] · [起動時の USBCTRL 初期化][boot44] · [E5 回避処理][e5code] · [RP2040 データシート §4.1.4、付録 B.5.4][rp]

| 観測 | 0.44.0 の該当箇所と原因 |
| --- | --- |
| `usbConfiguration=1` | `usb.go:113,291–313`。初期値は 0。標準 `SET_CONFIGURATION` が 1 を格納し、`GET_CONFIGURATION` はそれを直接返す。Bus Reset と次の `SET_ADDRESS` のどちらもこの値を変更しない。このため、次の構成が設定されるまで旧値が残る。 [標準要求と構成値][standard44] · [アドレス処理][address44] |
| 非 EP0 の Enable がすべて 1 | `machine_rp2_usb.go:21–75` の `initEndpoint` は `SET_CONFIGURATION` 時に各方向の DPRAM 制御ワードへ bit 31 を書く。Bus Reset から呼ばれる Control 分岐は EP0 OUT のバッファ制御だけを書き、EP1/EP2 の制御ワードとバッファには触れない。実測の `0xac0001c0 / 0xa8000240 / 0xa8000200` は `0x81 / 0x82 / 0x02` の順でリセット前後とも同値だった。 [エンドポイント初期化][init44] · [RP2040 データシート §4.1.2.7.3、表416][rp] |
| `USBDev.InitEndpointComplete=true` | `usb.go:296–313` が非 EP0 初期化後に true をセットしてクラスの `usbResetHandler` を呼ぶ。RP2040 の Bus Reset 分岐は準備フラグもクラス状態も停止しない。`usb/cdc/usbcdc.go:267–278` の `reset` は次の `SET_CONFIGURATION` で TX を再開するための処理であり、Bus Reset の IRQ からの呼び出しはない。 [構成処理][standard44] · [CDC ハンドラ登録][cdcEnable44] · [CDC の TX 復旧][cdcReset44] |
| `isEndpointHalt=true` | `usb.go:110,266–277` の `SET_FEATURE` フォールバックがグローバル変数に true を格納する。0.44.0 の Bus Reset 分岐と `SET_CONFIGURATION` はこれをクリアしないため、アドレス 0 の時点と Linux 再構成後の両方で true が残る。 [標準要求][standard44] · [RP2040 Bus Reset][irq44] |

USB 2.0 §9.1.1.3–§9.1.1.5 の状態遷移では、リセット後は Default（アドレス 0）、アドレス割り当て後は Address、有効な非ゼロの `SET_CONFIGURATION` 後に Configured となる。§5.3.1 は構成前の非 EP0 使用を認めず、§9.4.2 は Address 状態の `GET_CONFIGURATION` に 0 を要求する。Default 状態で同要求を受けたときの動作は未規定なので、T16 の構成値 1 は、アドレス 0 で保存した**内部変数の残留**として読む。T16 はピン上で非 EP0 へのトークン応答や、Address 状態の `GET_CONFIGURATION` を採取していない。アドレス 0 検出後の採取箇所は [pico/main.go](pico/main.go#L114)。 [USB 2.0 §5.3.1、§9.1.1、§9.4.2、§9.4.7][usb]

## 2. CDC 全 EP の Halt 報告と実ハードウェア

1. **試験刺激はソフトウェアフラグをセットした。** `usb.go:266–278` の `handleStandardSetup` で、`SET_FEATURE(ENDPOINT_HALT, wIndex=0x82)` は `usbStallHandler[2]` を探す。CDC の `EnableCDC`（351–382 行）は `StallHandler` を登録しない。T16 が追加するのも SETUP ハンドラだけなので、フォールバックは `isEndpointHalt=true` と EP0 の ZLP に進む。実際に DPRAM の STALL を立てる `SetStallEPIn(2)`・`SetStallEPOut(2)` はこの経路で呼ばれない。 [標準要求][standard44] · [CDC の EP 登録][cdcEnable44] · [DPRAM の STALL 操作][stall44]
2. **全 EP の `01 00` は同じソフトウェアビットを読んだ結果。** `usb.go:236–249` の `GET_STATUS` は応答を 0 で初期化した後、`setup.BmRequestType != 0` と `isEndpointHalt` だけで bit 0 を立てる。Endpoint recipient の判定や `wIndex` の EP 番号・方向の参照がない。正規の IN 要求では `bmRequestType=0x82`（endpoint）のほか `0x80`（device）や `0x81`（interface）もこの条件を通る。後二者への影響はコード上の帰結で、T16 の測定対象は endpoint の 3 要求。 [GET_STATUS 実装][standard44]
3. **測定した Bulk EP の実 STALL ビットは 0。** DPRAM の Buffer 0 STALL は bit 11（`0x0800`）。Bulk IN `0x82` / OUT `0x02` は、リセット前 `0x0010 / 0x2440`、アドレス 0 で `0x0010 / 0x2440`、再構成後 `0x0010 / 0x0440` で、いずれも bit 11 は 0。再構成後の Bulk IN/OUT で新しい 16 B のエコーも一致した。終了時に Halt を返した `0x81` は、T16 が有効ビットのある EP 制御ワードのみ採取しており、割り込み IN のバッファ制御ワードとトークン応答は未測定。ただし、試験の `SET_FEATURE(0x82)` から `0x81` のバッファへ書くコード経路はない。 [T16 の DPRAM 採取](pico/main.go#L49) · [RP2040 データシート §4.1.2.7.4、表417][rp]

USB 2.0 §9.4.5 は、Bulk/Interrupt の Halt 状態を対象 EP について返すよう求める。`SET_FEATURE(ENDPOINT_HALT)` による設定自体はオプションだが、機能を設定した場合は実際の STALL 動作が伴う。受理したうえでグローバル変数だけを立てる実装は、実ハードウェアと応答を不一致にする。また、同じ構成値でも `SET_CONFIGURATION` 後に Halt は 0 でなければならず、今回の再構成後の `01 00` はこの要件に反する。別経路で非 EP0 IN の STALL ビットを立てた場合、`initEndpoint` の Interrupt IN / Bulk IN 分岐は IN バッファ制御に触れないため、以後の上書きまでそのビットを保持し得る。今回の Bulk IN では、この残留を示すビットは観測されていない。 [USB 2.0 §8.4.5、§9.4.5、§9.4.9][usb] · [IN 側初期化][init44]

## 3. EP0 の STALL ビットが残っても復旧する理由

- **STALL の成立。** 未対応のベンダー要求で SETUP ハンドラが false を返すと、`handleUSBIRQ`（`machine_rp2040_usb.go:68–86`）は `USBDev.SetStallEPIn(0)` を呼ぶ。`machine_rp2_usb.go:186–196` は `armEPZeroStall` で `EP_STALL_ARM.EP0_IN` をセットし、EP0 IN バッファ制御に FULL（`0x8000`）と STALL（`0x0800`）をセットする。T16 はこの要求で `LIBUSB_ERROR_PIPE` を得た。 [SETUP IRQ][setup44] · [EP0 arm][address44] · [SetStallEPIn][stall44]
- **リセット直後の残留。** Bus Reset 分岐の `initEndpoint(0, CONTROL)`（`machine_rp2_usb.go:71–75`）が上書きするのは EP0 OUT の DATA1 と AVAIL だけ。IN 側の `0x00008800` はそのまま残る。`sendOnEP0DATADONE` や `EP_STALL_ARM` への明示的なクリアもない。試験時の継続オフセットは既に 0 で、転送途中の継続状態の残留は実測していない。`EP_STALL_ARM` のリセット直後の値も採取しておらず、IN のバッファビット単体から、その時点での STALL ハンドシェイクは判定できない。 [Bus Reset IRQ][irq44] · [EP0 初期化][init44] · [継続送信処理][setup44]
- **次の SETUP で復旧。** RP2040 は SETUP を専用 DPSRAM 領域に受け入れ、その受信時に `EP_STALL_ARM` の該当ビットをハードウェアでクリアする。バッファ側にビットがあっても arm が解除されれば EP0 の STALL 条件は成立しない。続く EP0 の応答は `sendUSBPacket` → `sendViaEPIn`（`machine_rp2_usb.go:89–104,164–183`）によって、STALL を含まないバッファ制御値で上書きされる。例えば `SET_ADDRESS` の ZLP や `GET_DESCRIPTOR` のデータ応答がこの経路を通る。再構成後の 18 B と 75 B の記述子は前と一致した。CDC は再構成による EP 再初期化と CDC の TX 再開処理の後、ライン設定の更新とエコーに成功した。 [RP2040 データシート §4.1.2.8.1–2、§4.1.4 EP_STALL_ARM][rp] · [EP0 送信準備][send44] · [バッファ制御の上書き][stall44] · [SET_ADDRESS][address44]

USB 2.0 §8.4.5、§8.5.3、§9.4 は、未対応要求による protocol stall と EP の Halt による functional stall を区別する。protocol stall は次の制御転送の SETUP で終了する。旧 DPRAM ビットの残留は T16 の内部初期化条件に反するが、そのビット単体では USB 2.0 上の EP0 通信不能を示さない。今回の EP0 の実測は、直後にビットが残り、その後の有効な SETUP で応答が復旧したというもの。 [USB 2.0 §8.4.5、§8.5.3、§9.4][usb]

## 4. 現行 dev との差分

| 経路 | 0.44.0 | dev `019d4561` で確認したコード |
| --- | --- | --- |
| Bus Reset | `machine_rp2040_usb.go:131–139`。E5 回避を無条件で実行後、アドレス 0 と EP0 OUT の初期化 | 同ファイル 131–143 行。D+ pull-up が有効なときだけ E5 回避を実行するガードが追加された。旧構成の破棄、非 EP0 の無効化、準備フラグ・Halt・EP0 IN のクリアは分岐に追加されていない。 [0.44.0 IRQ][irq44] · [dev IRQ][irqdev] |
| 標準 `SET_CONFIGURATION` | `usb.go:296–313`。非 EP0 を初期化し、構成値と準備フラグを更新する。グローバル Halt を保持 | `usb.go:334–391` の `usbSetConfiguration` / `usbStartConfiguration` / `usbStopConfiguration`。準備フラグと CDC の状態をいったん停止し、有効な非ゼロ値で再初期化・再開する。成功時には `isEndpointHalt=false`。RP2040 には `usbDeinitEndpoints` の登録がなく、非ゼロ時は既存 EP に対する再初期化。Bus Reset IRQ からこの停止処理を呼ぶ経路はない。 [dev 構成ライフサイクル][configdev] · [dev CDC stop/reset][cdcdev] · [dev RP2040 EP 初期化][rp2dev] |
| Halt 要求と EP0 | グローバル Halt のフォールバックと宛先非依存の `GET_STATUS`。EP0 Control 分岐は OUT のみ初期化 | `usb.go:255–299` の GET/SET/CLEAR の Halt ロジックは同じ。`machine_rp2_usb.go:22–78,187–229` の EP 初期化と STALL 処理も同じ。 [dev 標準要求][statusdev] · [dev RP2 初期化][rp2dev] · [dev RP2 STALL][stalldev] |

同じ刺激を現行 dev に適用した場合の**静的予測**は、アドレス 0 の段階で 0.44.0 と同様の残留があり、その後に Linux が `SET_CONFIGURATION(1)` を完了すれば、今回のグローバル Halt 由来の `GET_STATUS=01 00` は `00 00` になる、というもの。EP ごとの状態判定や、受理した `SET_FEATURE(ENDPOINT_HALT)` と実 STALL の不一致は残る。D+ pull-up ガードは Detach 中の E5 待ちに関する変更で、T16 の接続中の Bus Reset で観測された状態残留とは原因が異なる。 [dev Bus Reset][irqdev] · [dev 標準要求][statusdev] · [dev 構成処理][configdev]

## 5. 最小修正案

1. **RP2040 の Bus Reset で旧構成を破棄する。** `machine_rp2040_usb.go` の Bus Reset 分岐に、データ転送を停止して準備フラグを false にする経路を加える。dev では既存の `usbStopConfiguration()` を使える。構成値を 0、インターフェース代替設定と Remote Wakeup を初期値に戻し、旧 Halt を破棄する。DPRAM の非 EP0 の IN/OUT を無効にし、バッファ状態と PID 管理、旧転送の完了通知を初期化する。旧構成の完了通知が CDC の送受信を再開しないように、同じ IRQ 内で Bus Reset を消費した場合は旧 BUFF_STATUS を処理しない。EP を解除する際はバッファ所有権の扱いを守り、全リビジョンに対して `EP_ABORT` を無条件に使わない。RP2040B0/B1 には E2 がある。 [現行 IRQ 処理順][irqdev] · [dev の停止処理][configdev] · [RP2040 データシート §4.1.2.7.4、§4.1.4 EP_ABORT/BUFF_STATUS、付録 B.5.1][rp]
2. **EP0 の旧制御転送を破棄する。** Bus Reset で `sendOnEP0DATADONE` の継続情報と EP0 IN/OUT バッファ制御、`EP_STALL_ARM` をクリアし、アドレス 0 と EP0 OUT を既存の初期化経路で準備する。リセット後の SETUP 専用領域を消去しないよう、起動用の `_usbDPSRAM.clear()` をそのまま呼び出さない。リセット処理と次の有効な SETUP の処理順を維持する。 [DPRAM 定義と起動用 clear][dpram44] · [EP0 SETUP と STALL の仕様][rp]
3. **RP2040 の Halt の参照先を実 EP の方向別状態に合わせる。** `GET_STATUS` の recipient を判別し、Endpoint recipient では `wIndex` のアドレスと方向を検証して対象 IN/OUT の DPRAM STALL 状態を返す。受理する非 EP0 の `SET_FEATURE/CLEAR_FEATURE(ENDPOINT_HALT)` も同じ方向の実状態を更新し、clear は対象方向のデータトグルを DATA0 に戻す。送信・再アーム経路が Halt 中のバッファを上書きしないようにし、再構成時には IN/OUT 両方を初期化する。既存の標準要求処理に RP2040 の状態取得・更新を接続すれば、全 EP 共用フラグに依存せず、今回の報告値と実ハードウェアの食い違いを解消できる。 [標準要求の現行経路][statusdev] · [RP2040 の方向別 STALL 操作][stalldev] · [USB 2.0 §9.1.1.5、§9.4.1、§9.4.5][usb]

[release]: https://github.com/tinygo-org/tinygo/tree/344590c7152e620f3b5369fc289e5d91caf9649d
[dev]: https://github.com/tinygo-org/tinygo/tree/019d456185ba701871ec2015ed868f3559ebfe3d
[irq44]: https://github.com/tinygo-org/tinygo/blob/344590c7152e620f3b5369fc289e5d91caf9649d/src/machine/machine_rp2040_usb.go#L131-L139
[boot44]: https://github.com/tinygo-org/tinygo/blob/344590c7152e620f3b5369fc289e5d91caf9649d/src/machine/machine_rp2040_usb.go#L12-L51
[setup44]: https://github.com/tinygo-org/tinygo/blob/344590c7152e620f3b5369fc289e5d91caf9649d/src/machine/machine_rp2040_usb.go#L64-L109
[address44]: https://github.com/tinygo-org/tinygo/blob/344590c7152e620f3b5369fc289e5d91caf9649d/src/machine/machine_rp2040_usb.go#L141-L163
[e5code]: https://github.com/tinygo-org/tinygo/blob/344590c7152e620f3b5369fc289e5d91caf9649d/src/machine/machine_rp2040_usb_fix_usb_device_enumeration.go#L15-L113
[init44]: https://github.com/tinygo-org/tinygo/blob/344590c7152e620f3b5369fc289e5d91caf9649d/src/machine/machine_rp2_usb.go#L21-L77
[send44]: https://github.com/tinygo-org/tinygo/blob/344590c7152e620f3b5369fc289e5d91caf9649d/src/machine/machine_rp2_usb.go#L89-L104
[stall44]: https://github.com/tinygo-org/tinygo/blob/344590c7152e620f3b5369fc289e5d91caf9649d/src/machine/machine_rp2_usb.go#L164-L228
[dpram44]: https://github.com/tinygo-org/tinygo/blob/344590c7152e620f3b5369fc289e5d91caf9649d/src/machine/machine_rp2_usb.go#L230-L286
[standard44]: https://github.com/tinygo-org/tinygo/blob/344590c7152e620f3b5369fc289e5d91caf9649d/src/machine/usb.go#L236-L319
[cdcEnable44]: https://github.com/tinygo-org/tinygo/blob/344590c7152e620f3b5369fc289e5d91caf9649d/src/machine/usb.go#L351-L383
[cdcReset44]: https://github.com/tinygo-org/tinygo/blob/344590c7152e620f3b5369fc289e5d91caf9649d/src/machine/usb/cdc/usbcdc.go#L267-L278
[irqdev]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/machine_rp2040_usb.go#L64-L143
[rp2dev]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/machine_rp2_usb.go#L22-L78
[stalldev]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/machine_rp2_usb.go#L187-L229
[statusdev]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/usb.go#L255-L299
[configdev]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/usb.go#L334-L391
[cdcdev]: https://github.com/tinygo-org/tinygo/blob/019d456185ba701871ec2015ed868f3559ebfe3d/src/machine/usb/cdc/usbcdc.go#L362-L387
[usb]: https://www.usb.org/document-library/usb-20-specification
[rp]: https://datasheets.raspberrypi.com/rp2040/rp2040-datasheet.pdf

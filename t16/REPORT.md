# T16 Bus Reset State Initialization Test

**単発試験の結果は FAIL。** Bus Reset によって USB アドレスは 0 に戻ったが、構成値 1、非 EP0 の有効ビット、旧 Halt 状態が残った。Linux の再構成後も CDC の 3 エンドポイントの `GET_STATUS` は Halt を報告した。一方、EP0 の記述子取得と CDC の双方向通信は復旧した。

## 実行条件

| 項目 | 実測・設定 |
| --- | --- |
| ホスト | Raspberry Pi 3 Model B Rev 1.2、`raspberrypi` (`192.168.0.52`)、Linux `6.18.60+rpt-rpi-v8` / arm64 |
| 対象 | RP2040 Raspberry Pi Pico、物理ポート `1-1.2`、`cafe:5a16`、`/dev/bus/usb/001/044` |
| ビルド | TinyGo 0.44.0、LLVM 22.1.4、Go 1.27.4、`-target=pico -serial=usb`、libusb 1.0.28 |
| UF2 SHA-256 | `380b38750aac0780f070c421d8bf9fc45def6e451e3a5cae9b45494887a09f5d` |
| 刺激 | `libusb_reset_device` を 1 回。カーネルログに `usb 1-1.2: reset full-speed USB device number 44 using dwc_otg`、呼び出しは 175.953 ms で成功 |
| 実行時刻 | 2026-12-25 21:34:38.356571475 ～ 21:34:38.573906900 JST、全体 217.336 ms、試行 215.112 ms |
| 集計 | 完了 1 / 要求 1。PASS 0、FAIL 1、TIMEOUT 0、ERROR 0、ABORTED 0。失敗率 100%（FAIL + TIMEOUT + ERROR / 完了試行 = 1/1） |
| 生データ | [CSV](results/t16-20261225T213438.356571475+0900.csv) |

初回の UF2 転送後は BOOTSEL の切断まで確認できたが、試験ファームウェアの列挙を確認できなかった。手動で同じ Pico を BOOTSEL に戻し、起動時の Detach/Attach を省いて公開 API から診断ハンドラを登録する版を書き込むと、`cafe:5a16` が列挙された。初回の未列挙の原因は未確定で、試行数には含めていない。

## リセット前後の比較

| 観測項目 | リセット前 | アドレス 0 検出時 | Linux 再構成後 |
| --- | --- | --- | --- |
| USB アドレス | 44 | **0** | 44 |
| 構成値 | 標準要求 1、内部値 1 | **内部値 1（期待値 0）** | 標準要求 1、内部値 1 |
| 非 EP0 の有効ビット（`0x81`、`0x82`、`0x02`） | すべて 1 | **すべて 1（期待値 0）** | すべて 1 |
| TinyGo の EP 準備フラグ | true | **true（期待値 false）** | true |
| Halt | Bulk IN に `SET_FEATURE`、`GET_STATUS(0x82)=01 00` | **内部 Halt=true（期待値 false）** | **3 EP の `GET_STATUS` がすべて `01 00`（期待値 `00 00`）** |
| EP0 | デバイス記述子 18 B、構成記述子 75 B。直前に未対応要求へ STALL | **IN バッファ制御 `0x00008800` に STALL ビットが残留**。継続オフセット 0 | 両記述子を取得し、リセット前と全バイト一致 |
| CDC | DTR/RTS ともに 1、57600 8N1、16 B エコー一致 | DTR/RTS ともに 1、RX バッファ 0 B | 57600 8N1 を読み戻し、38400 8N1 に設定し直して確認。別の 16 B エコーが一致 |

USB 2.0 §9.1.1.3 は Bus Reset 後の Default 状態を規定し、§5.3.1 は構成前に非 EP0 エンドポイントを使用できないことを定めている。§9.4.5 は構成後の Halt 状態の報告を規定する。今回、Default 相当の時点で内部の旧構成とエンドポイント有効ビットが残った。再構成後の Halt 応答はホストからも確認できた。 [USB 2.0 Specification](https://www.usb.org/document-library/usb-20-specification)

アドレス 0 の行は Pico が USB 割り込み処理後に保存した内部状態で、この時点の USB トークン応答は測定していない。EP0 の STALL ビットの残留と EP0 の通信復旧は両方観測できた。非 EP0 の DATA0、物理的な STALL 応答、GP28 LED の点灯と配線は現地で未確認。DTR/RTS とラインコーディングの保持は参考記録であり、FAIL の条件には含めていない。症状の再現は 1 回で、根本原因は未確定。

## 使用コマンド

```sh
cd ~/cdctest
export PATH=/usr/local/go/bin:$PATH
tinygo build -target=pico -serial=usb -o t16/results/t16.uf2 t16/pico/main.go
go build -o t16/results/t16-pc t16/pc/*.go
go vet t16/pc/*.go
# lsusb、findmnt、udevadm で 1-1.2 の BOOTSEL を確認して書き込み
cp t16/results/t16.uf2 /media/user/RPI-RP2/
lsusb -d cafe:5a16
sudo -n t16/results/t16-pc -port 1-1.2 -count 1
```

## 現行 dev `019d4561` の単発試験

**総合結果は FAIL。** [ANALYSIS.md の静的予測](ANALYSIS.md#4-現行-dev-との差分) と実測が一致した。Bus Reset 直後は 0.44.0 と同じ初期化漏れが残り、Linux の再構成後は CDC の 3 エンドポイントの `GET_STATUS` がすべて `00 00` に変わった。

| 項目 | 実測・設定 |
| --- | --- |
| TinyGo | 公式 Linux arm64 ビルド `0.46.0-dev-019d4561`、埋め込み `vcs.revision=019d456185ba701871ec2015ed868f3559ebfe3d`、`vcs.modified=false`。LLVM 22.1.4、ビルドに使用した Go 1.27.4。 [対象コミットの Linux CI][dev-linux-ci] |
| アーカイブ SHA-256 | `5bfa5b12532dbcc2fbbab1b0b28cdd9b316e9d900b75e2c5411b5371da696eb4`（公開値と一致） |
| UF2 SHA-256 | `0a2ff9ed575a8f43a70904fc46c6f02ea1e3532515ee923ed1efce32ea544cb9` |
| 対象・条件 | 0.44.0 と同じ Raspberry Pi および Pico。同一の T16 ソースとホストバイナリを使用。物理ポート `1-1.2`、`cafe:5a16`、`/dev/bus/usb/001/046`。 |
| 刺激 | `libusb_reset_device` を 1 回実行し、160.794 ms で成功。カーネルログに `usb 1-1.2: reset full-speed USB device number 46 using dwc_otg` を確認。 |
| 時刻・所要時間 | 2026-12-25 21:52:33.896147060 ～ 21:52:34.097615678 JST。全体 201.469 ms、試行 199.542 ms。 |
| 集計 | 完了 1 / 要求 1。PASS 0、FAIL 1、TIMEOUT 0、ERROR 0、ABORTED 0。失敗率 100%（FAIL + TIMEOUT + ERROR / 完了試行 = 1/1）。 |
| 生データ | [dev 試験 CSV](results/t16-20261225T215233.896147060+0900.csv) |

| 観測項目 | 0.44.0 の実測 | dev の静的予測 | dev の実測 |
| --- | --- | --- | --- |
| リセット直後の USB アドレス | 0 | 0 | 0 |
| リセット直後の内部 Configuration | 1 | 旧値 1 が残る | **1** |
| リセット直後の非 EP0 Enable（`0x81 / 0x82 / 0x02`） | すべて 1 | すべて 1 のまま | **すべて 1**。制御ワードは `0xac0001c0 / 0xa8000240 / 0xa8000200`。 |
| リセット直後の準備フラグと内部 Halt | 両方 true | 両方 true のまま | **両方 true** |
| リセット直後の EP0 IN バッファ制御 | `0x00008800` | STALL ビットが残る | **`0x00008800`**。継続オフセットは 0。 |
| Linux 再構成後の内部 Halt | true | false | **false** |
| Linux 再構成後の `GET_STATUS(0x81 / 0x82 / 0x02)` | すべて `01 00` | すべて `00 00` | **すべて `00 00`** |

アドレス 0 で採取した 40 B のスナップショットは 0.44.0 と全バイト一致した。dev でも、リセット前に `SET_FEATURE(ENDPOINT_HALT, 0x82)` を発行した後の `GET_STATUS(0x82)` は `01 00` だった。Linux 再構成後に構成値 1 と内部 Halt=false を確認し、EP0 の記述子 18 B と 75 B はリセット前と全バイト一致した。CDC の再設定も成功し、再構成後の 16 B のエコーが一致した。再構成後の Halt 応答の改善はこの試行で確認できた。EP ごとの Halt の実装が修正されたかどうかは、この刺激では判定できない。

### dev 試験の実行コマンド

```sh
cd ~/cdctest
export PATH=/usr/local/go/bin:$PATH
dev=t16/results/toolchain-019d4561/tinygo/bin/tinygo
"$dev" version
go version -m "$dev" | grep 'vcs.revision='
"$dev" build -target=pico -serial=usb -o t16/results/t16-dev-019d4561.uf2 t16/pico/main.go
# ttyACM0 が対象ポート 1-1.2 の T16 であり、使用中でないことを確認した時点で実行
stty -F /dev/ttyACM0 1200 hupcl
# 同じポートの BOOTSEL とマウント元を確認して書き込み
cp t16/results/t16-dev-019d4561.uf2 /media/user/RPI-RP2/
lsusb -d cafe:5a16
sudo -n t16/results/t16-pc -port 1-1.2 -count 1
```

[dev-linux-ci]: https://github.com/tinygo-org/tinygo/actions/runs/51779812290

## RP2040 Bus Reset 構成初期化の修正後

`fix/rp2040-usb-bus-reset`（ベース `019d456185ba701871ec2015ed868f3559ebfe3d`）で既存 T16 を 1 回実行した。**修正対象の状態は初期化され、再構成後の通信も復旧した。** T16 の総合判定は EP0 IN STALL ビットの残留により FAIL。

Bus Reset を IRQ 内で先に処理し、旧 SETUP とバッファ完了通知を破棄する。`usbStopConfiguration()` を使ってエンドポイント準備と CDC の転送状態を停止し、構成値、代替設定、Remote Wakeup、内部 Halt を初期化する。非 EP0 の両方向を無効化してから DPRAM のバッファ制御と PID 管理をクリアする。RP2040-E2 のあるリビジョンにも対応するため `EP_ABORT` を使わず、既存の RP2040-E5 回避処理を維持した。 [RP2040 データシート §4.1.2.7.1、付録 B.5.1 と B.5.4](https://datasheets.raspberrypi.com/rp2040/rp2040-datasheet.pdf)

| 項目 | 修正前 dev | 修正後 |
| --- | --- | --- |
| アドレス 0 での内部 Configuration | 1 | **0** |
| 非 EP0 制御ワード（`0x81 / 0x82 / 0x02`） | `ac0001c0 / a8000240 / a8000200` | **すべて `00000000`（無効）** |
| EP 準備フラグ、内部 Halt | `true / true` | **`false / false`** |
| Bulk IN/OUT バッファ制御 | `00000010 / 00002440` | **両方 `00000000`** |
| EP0 IN バッファ制御 | `00008800` | `00008800`。STALL ビットが残留。 |
| 再構成後の `GET_CONFIGURATION` と CDC 3 EP の `GET_STATUS` | `01`、すべて `00 00` | `01`、すべて `00 00` |
| 再構成後の通信 | 記述子取得と 16 B エコー成功 | 記述子 18 B と 75 B がリセット前と一致。38400 8N1 の読み戻しと 16 B エコーに成功。 |

| 実行条件 | 実測・設定 |
| --- | --- |
| ファームウェア | 指定ブランチを `TINYGOROOT` に指定し、Windows の既存 TinyGo `0.46.0-dev-019d4561`、Go 1.27.1、LLVM 22.1.4 でビルド。修正前 dev の UF2 は Linux / Go 1.27.4 でビルド。 |
| UF2 SHA-256 | `7d9e98bab787f05a8080bafea4bea7a43c2a8f98c72f35e2f9a7d080f057bc3a` |
| 対象と刺激 | 同一の Raspberry Pi と Pico、物理ポート `1-1.2`、`cafe:5a16`、`/dev/bus/usb/001/048`。既存のホストバイナリで `libusb_reset_device` を 1 回実行し 165.572 ms で成功。カーネルログでもポートリセットを確認。 |
| 時刻・所要時間 | 2026-12-25 22:00:49.882835309 ～ 22:00:50.089468591 JST。全体 206.633 ms、試行 204.794 ms。 |
| 集計 | 完了 1 / 要求 1。PASS 0、FAIL 1、TIMEOUT 0、ERROR 0、ABORTED 0。失敗率 100%（FAIL + TIMEOUT + ERROR / 完了試行 = 1/1）。 |
| 生データ | [修正後の CSV](results/t16-20261225T220049.882835309+0900.csv) |

EP0 STALL と `GET_STATUS` の EP 別判定は別課題。CDC の停止処理は既存仕様どおり TX/RX リングのデータを保持する。今回の T16 はリセット時に進行中の CDC 転送を意図的に作るケースを含まないため、その条件での回復は未検証。

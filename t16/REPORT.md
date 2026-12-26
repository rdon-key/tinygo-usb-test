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

## 2026-12-26 RP2040 USB Bus Reset 予備試験

**ベースライン T16 通常は想定どおり FAIL、修正版の tasks は全項目 PASS。修正版の cores では S1 がシリアルポートのオープン時に ERROR となり、そこで中断した。** S1 cores の CDC 転送は始まっておらず、S2 cores、T16 cores 通常、T16 cores 競合は未実行。再試行、権限変更、実装変更は行っていない。

### 試験環境とビルド条件

| 項目 | 確認結果 |
| --- | --- |
| Raspberry Pi と Pico | `raspberrypi`（192.168.0.52）、Linux `6.18.60+rpt-rpi-v8`、aarch64。Pico（RP2040）は物理ポート `1-1.2`。BOOTSEL `2e8a:0003` の `RPI-RP2` マウント元を同じ物理ポートに照合して書き込んだ。runtime は S1/S2 が `2e8a:000a`、T16 が `cafe:5a16`。 |
| 試験コード | `b1f8b7ab06d3dacc751bcc65123021ace9f5ac39`。比較の両側で同じ T16 ホストバイナリ、firmware ソースとビルドスクリプトを使用。Linux ホストは Go 1.27.4、libusb 1.0.28、GCC 14.2.0。 |
| TinyGo ソース | 修正前は分離した worktree の `019d456185ba701871ec2015ed868f3559ebfe3d`（追跡差分なし）。修正版は `fix/rp2040-usb-bus-reset` の同 HEAD と既存作業差分。修正版の差分 SHA-256 は `effb5f342ccc3e06cbaee4157927c21b173ea123296f3ae01c891714335ded4d`。試験前後の差分ハッシュが一致。 |
| ビルド | 同一の Windows TinyGo `0.46.0-dev-019d4561`、Go 1.27.1、LLVM 22.1.4。全成果物で `-target=pico -serial=usb`、scheduler を明示。最適化の指定なし。T16 は両方とも firmware identity と manifest を使用し、全書込み前に UF2 の SHA-256 を manifest と照合。 |
| 実行範囲 | S1 は 1,024 B を一度。S2 の一巡は README の 64 B／休止なし、20,000 B／休止なし、20,000 B／20 ms をそれぞれ一度、各条件の前に firmware を書き込んで再起動。T16 通常は 1 回のポートリセット。 |

### T16 通常の修正前後

| 判定項目 | 修正前 `tasks` | 修正版 `tasks` |
| --- | --- | --- |
| 旧構成での CDC ラインコーディング、16 B エコー | PASS | PASS |
| class stop | FAIL、0 回 | PASS、1 回 |
| Configuration | FAIL、1 → 1 | PASS、1 → 0 |
| Interface alternate | PASS、1 → 0 | PASS、1 → 0 |
| クラス準備 | FAIL、true → true | PASS、true → false |
| 論理 Halt | FAIL、true → true | PASS、true → false |
| Remote Wakeup enable | FAIL、true → true | PASS、true → false |
| CDC 非 EP0 Enable | FAIL、111 → 111 | PASS、111 → 000 |
| 再構成の Configuration、準備フラグ、記述子 | PASS、構成 1 で復旧、記述子一致 | PASS、構成 1 で復旧、記述子一致 |
| 再構成直後のバッファ制御（0x81／0x82／0x02） | FAIL、`00000000 / 00000010 / 00000440` | PASS、`00000000 / 00000000 / 00000440` |
| 再構成直後の内部 PID 初期化 | PASS、`37 → 07` | PASS、`37 → 07` |
| 再構成後の GET_CONFIGURATION、CDC 設定、16 B エコー | PASS | PASS |
| 総合 | 1 試行完了、FAIL 1 | 1 試行完了、PASS 1 |

修正前は 13:38:00.773〜13:38:00.977 JST、リセット呼出し 161.180 ms。修正版は 13:39:20.418〜13:39:20.625 JST、リセット呼出し 161.895 ms。Linux のログでも両方の `1-1.2` のポートリセットを確認した。修正版の Default 標本では無効な bulk バッファに旧制御語が残り、再構成標本では期待値を確認した。無効中のバッファ生値、EP0 生ビット、内部 PID 観測からバス上の挙動は断定しない。

### S1／S2 と cores 試行

| scheduler | 試験 | 結果 |
| --- | --- | --- |
| tasks | S1 1,024 B | PASS。受信 1,024 B、SHA-256 一致。 |
| tasks | S2 64 B、0 ms | PASS。受信 64 B、mismatch 0、Buffered 63 B。 |
| tasks | S2 20,000 B、0 ms | PASS。受信 20,000 B、mismatch 0、Buffered 63 B。 |
| tasks | S2 20,000 B、20 ms | PASS。受信 20,000 B、mismatch 0、Buffered 511 B。 |
| cores | S1 1,024 B | ERROR。13:39:29.416 JST に新規列挙直後の `/dev/ttyACM0` を開けず、`permission denied`。転送未開始。 |
| cores | S2 一巡 | 未実行。 |
| cores | T16 通常 1 回 | 未実行。 |
| cores | T16 競合 10 回 | 実施 0/10、成立 0、NOT_TESTED 判定 0。競合成立率は算出不可。未実行の 10 回を NOT_TESTED に数えない。 |

事後確認ではデバイスは同じポート `1-1.2` の `/dev/ttyACM0`、権限は `root:dialout` の `0660` で、実行ユーザーは dialout に所属し読み書き可能だった。カーネルによる tty 作成直後にユーザー側が開いたため、権限適用との時間差が候補。失敗時刻のパーミッションは採取していないため、理由の確定や CDC の回帰判定には使えない。手動の BOOTSEL 操作は不要だった。

**正式反復試験への移行は保留。** tasks の予備試験では初期化と復旧を確認できた。次の予備試験ではシリアルノードの存在に加え、udev 処理後の実行ユーザーの読み書き権限を確認してから cores の未完了項目を評価する。今回の cores 競合からは成立率や並行復旧について結論を出せない。

### 保存先

- [実行ログと終了コード](results/prelim-20261226-133539-5507/logs) · [S1/S2 集計 CSV](results/prelim-20261226-133539-5507/s1-s2-summary.csv) · [カーネル USB ログ](results/prelim-20261226-133539-5507/kernel-usb.log) · [事後の権限確認](results/prelim-20261226-133539-5507/usb-postcheck.txt)
- [修正前 T16 の CSV](results/prelim-20261226-133539-5507/baseline-t16-tasks/t16-v3-normal-20261226T133800.772951625+0900.csv) · [修正版 T16 tasks の CSV](results/prelim-20261226-133539-5507/patched-t16-tasks-normal/t16-v3-normal-20261226T133920.418466941+0900.csv)
- [修正前のビルドマニフェストと UF2](results/prelim-20261226-133539-5507/baseline) · [修正版のビルドマニフェストと UF2](results/prelim-20261226-133539-5507/patched) · [ホストバイナリの SHA-256](results/prelim-20261226-133539-5507/host-sha256.txt)

生データの保存先はローカルの `t16/results/prelim-20261226-133539-5507/` と Raspberry Pi の `/home/user/cdctest/t16/results/prelim-20261226-133539-5507/`。既存の試験結果には上書きしていない。

### 2026-12-26 13:47 JST 修正版 cores の再開

前回の修正版 UF2、ビルドマニフェスト、Linux ホストバイナリを再利用し、バイナリと UF2 の SHA-256 を照合した。試験コードは同じ `b1f8b7ab06d3dacc751bcc65123021ace9f5ac39`、TinyGo の追跡差分 SHA-256 も前回と一致した。完了済みの tasks と修正前のベースラインは再実行していない。

各ファームウェアの書き込み後、シリアルノードの生成を待って `udevadm settle --timeout=15` を実行した。再取得した `/dev/ttyACM0` が物理ポート `1-1.2` に属し、想定した VID:PID に一致することと、実行ユーザー `user` が読み書きできることを毎回確認した。ノードは `root:dialout`、`0660`。T16 では libusb を実行する root が該当 USB ノードを読み書きできることも確認した。権限設定は変更していない。

| 試験 | 実行結果 |
| --- | --- |
| S1 1,024 B | PASS。受信 1,024 B、SHA-256 一致。前回のオープン時の権限エラーは再現しなかった。 |
| S2 64 B、0 ms | PASS。受信 64 B、mismatch 0、Buffered 63 B。 |
| S2 20,000 B、0 ms | PASS。受信 20,000 B、mismatch 0、Buffered 63 B。 |
| S2 20,000 B、20 ms | PASS。受信 20,000 B、mismatch 0、Buffered 511 B。 |
| T16 通常 | PASS 1/1。13:48:17.871〜13:48:18.089 JST、リセット呼出し 174.404 ms。 |
| T16 競合 | 1/10 回完了。総合 ERROR 1、PASS 0、FAIL 0、TIMEOUT 0、ABORTED 0、総合 NOT_TESTED 0。残り 9 回は未実行。 |

T16 通常では class stop を 1 回観測した。Default 標本で構成と alternate は `1 → 0`、クラス準備・論理 Halt・Remote Wakeup enable はすべて解除、非 EP0 Enable は `111 → 000`。再構成のバッファ語は `00000000 / 00000000 / 00000440`（0x81／0x82／0x02）、内部 PID は `37 → 07`。構成 1、記述子、CDC 設定の復元と 16 B エコーを確認した。

T16 競合の 1 回目は 13:48:26.004〜13:48:26.225 JST、リセット呼出し 175.486 ms。class stop 1 回、構成と alternate の初期化、準備・Halt・Wakeup の解除、構成 1 への復帰は PASS。core 1 の Write は 4 回で合計 64 B を返し、短い戻り値やエラーはなく、ホストはリセット前に writer フレームを 1 件受信した。再構成後に新エコーを要求したところ、最初の bulk IN `0x82` で `LIBUSB_ERROR_OVERFLOW (-8)`（報告 0/16 B）が発生した。指定の中断条件に従って終了し、再試行や試験コードの修正は行っていない。

競合の成立判定は **0/1 回（0%）、競合項目の NOT_TESTED は 1 回**。予定の 10 回は完了していない。1 回目の総合結果は通信の ERROR が優先されるため、総合 NOT_TESTED には数えない。CDC がリセットをまたいで保持した複数の writer フレームを一つの bulk IN パケットにまとめ、ホスト側の 16 B 受信バッファを超えた可能性がある。バスキャプチャによる実パケット長の確認は行っていないため、これを原因または TinyGo の回帰と確定することはできない。

**正式反復試験への移行は引き続き保留。** 通常試行と S1／S2 は tasks・cores とも確認済み。競合試行の復旧判定では、USB パケットの受信と 16 B の試験フレームへの分割を区別して確認する必要がある。

- [再開ログと終了コード](results/prelim-20261226-133539-5507/resumed-logs) · [S1/S2 再開結果 CSV](results/prelim-20261226-133539-5507/resumed-s1-s2-summary.csv) · [カーネル USB ログ](results/prelim-20261226-133539-5507/resumed-kernel-usb.log)
- [T16 cores 通常 CSV](results/prelim-20261226-133539-5507/resumed-t16-cores-normal/t16-v3-normal-20261226T134817.870828871+0900.csv) · [T16 cores 競合 CSV](results/prelim-20261226-133539-5507/resumed-t16-cores-contention/t16-v3-cdc-tx-reset-20261226T134826.003851558+0900.csv)

### 2026-12-26 14:13 JST ホスト受信修正後の cores 競合 10 回

前回の `LIBUSB_ERROR_OVERFLOW` 後に修正したホスト受信処理を Raspberry Pi 上で Go 1.27.4 により再ビルドした。バイナリ SHA-256 は `d9cb26f8feb3ee03430c3178245becdb3d69debf1f98542a6c809647d5e2749f`。試験コードは HEAD `b1f8b7ab06d3dacc751bcc65123021ace9f5ac39` に対するホスト側の未コミット修正を含む。ファームウェアは前回の修正版 cores と同じ BuildID `fc678bc98e062b1c61c6921d466948a9ae6d4c710976b2f05824923f`、UF2 SHA-256 `1d232a25d956982f9728a1ec1510c98a2d5ef0d9f023fff11d2eb132aefbe5da`。保存済み manifest の `FirmwareSHA256` と照合し、TinyGo の HEAD `019d456185ba701871ec2015ed868f3559ebfe3d` と追跡差分 SHA-256 `effb5f342ccc3e06cbaee4157927c21b173ea123296f3ae01c891714335ded4d` も前回の記録と一致した。ファームウェアの新規ビルドは行っていない。

Pico の BOOTSEL `2e8a:0003`、`RPI-RP2` のマウント元 `/dev/sda1` と物理ポート `1-1.2` を照合して同一 UF2 を再書き込みした。runtime は `cafe:5a16`、`/dev/ttyACM0`、USB ノード `/dev/bus/usb/001/080`。`udevadm settle --timeout=15` 後に実行ユーザーのシリアル読み書き権限と root の USB ノード読み書き権限を確認した。権限設定は変更していない。S1、S2、T16 通常試験は再実行していない。

実行は `sudo -n ./t16-pc -manifest <上記 manifest> -port 1-1.2 -count 10 -cdc-tx-reset -out <新規 CSV ディレクトリ>`。14:13:59.201～14:14:01.412 JST に **10/10 回を完了**。総合判定は PASS 0、FAIL 0、ERROR 0、TIMEOUT 0、ABORTED 0、NOT_TESTED 10。競合成立は **0/10 回（0%）**。全回で class stop は 1 回、Configuration と alternate は `1 → 0`、クラス準備・論理 Halt・Remote Wakeup enable の解除を確認した。再構成後の構成 1、CDC Write の正常終了、新エコーの一致はそれぞれ 10/10 回。Write 試行区間と class stop の重なりは一度も観測されなかったため、並行競合時の安全性は未検証のまま。

各試行でリセット前に当該 nonce の writer フレームを 1 件受信し、リセット後に残り `4, 2, 4, 1, 3, 6, 4, 3, 4, 1` 件、合計 32 件をすべて識別してから新エコーと照合した。Bulk IN の最大実受信長は 64 B。64 B の一括受信は 5 試行で観測し、以前の 16 B バッファ起因と考えられた `LIBUSB_ERROR_OVERFLOW` は **0/10 回**。未知のデータ、旧試行 nonce、送信数上限超過、短い Write、Write エラーは記録されていない。バスキャプチャは実施しておらず、前回の OVERFLOW の実パケット長を事後確定することはできない。

競合成立が 0 回のため正式な競合試験の合格判定と正式反復試験への移行判断は保留する。今回の結果は受信修正後の OVERFLOW 非再発、残留フレームの識別、新エコーによる復旧を示す。指定された 10 回を超える追加試行や異常時の自動修正は行っていない。

- [実行ログ](results/t16-overflow-resume-20261226/run.log) · [CSV](results/t16-overflow-resume-20261226/csv/t16-v3-cdc-tx-reset-20261226T141359.201100096+0900.csv) · [ビルドマニフェスト](results/t16-overflow-resume-20261226/t16-pico-cores-fc678bc98e062b1c61c6921d466948a9ae6d4c710976b2f05824923f.json)

### 2026-12-26 14:21 JST ホスト受信修正後の cores 競合、追加の 10 回

前節とは別の新規実行。Raspberry Pi の Go 1.27.4 で修正済みホストソースを再ビルドした。新バイナリ SHA-256 は `5efb8d2a3f5f7c8bcbad09dd418b82544419d174f098e76abab4b2bd5792d77b`。Pico は前回実行後も物理ポート `1-1.2` 上で `cafe:5a16` として列挙されており、同じ修正版 cores ファームウェアを継続使用した。ファームウェアの再ビルド・再書き込みは行っていない。保存済み UF2 の SHA-256 `1d232a25d956982f9728a1ec1510c98a2d5ef0d9f023fff11d2eb132aefbe5da` は manifest の `FirmwareSHA256` と一致。実機の identity は各試行で manifest の BuildID `fc678bc98e062b1c61c6921d466948a9ae6d4c710976b2f05824923f` と一致した。TinyGo HEAD `019d456185ba701871ec2015ed868f3559ebfe3d` と追跡差分 SHA-256 `effb5f342ccc3e06cbaee4157927c21b173ea123296f3ae01c891714335ded4d` も前回と一致。`udevadm settle --timeout=15` 後、対象 `/dev/ttyACM0` の読み書き権限、未使用状態、root からの USB ノード `/dev/bus/usb/001/080` へのアクセスを確認した。権限変更は行っていない。

`-count 10 -cdc-tx-reset` を 14:21:30.501～14:21:32.668 JST に実行し、**10/10 回を完了**。結果は PASS 0、FAIL 0、ERROR 0、TIMEOUT 0、ABORTED 0、NOT_TESTED 10。競合成立は **0/10 回（0%）**。各回で class stop 1 回、構成状態の初期化と再構成、core 1 CDC Write の正常終了、新エコーの一致を確認した。NOT_TESTED は Write 試行区間と class stop の重なりが観測されなかった競合項目だけに由来する。競合時の安全性は引き続き未検証。

リセット前に当該試行の writer フレームを毎回 1 件、計 10 件受信した。リセット後の旧 writer フレームは試行順に `3, 1, 4, 3, 4, 5, 4, 1, 4, 4` 件、計 33 件を識別し、新エコーは 10/10 回一致した。Bulk IN の最大実受信長は 64 B、64 B の一括受信は 6 試行。`LIBUSB_ERROR_OVERFLOW` の再発は **0/10 回**。未知データ、旧試行 nonce、送信数上限超過、短い Write、Write エラーの記録はない。総合 `NOT_TESTED` によりホストプロセスは終了コード 1 を返したが、実行中断を示すものではない。S1／S2／T16通常は再実行していない。正式反復試験への移行判断は競合成立の証拠が得られるまで保留する。

- [追加実行ログ](results/t16-overflow-resume2-20261226/run.log) · [追加 CSV](results/t16-overflow-resume2-20261226/csv/t16-v3-cdc-tx-reset-20261226T142130.501562891+0900.csv) · [同一ファームウェアのビルドマニフェスト](results/t16-overflow-resume2-20261226/t16-pico-cores-fc678bc98e062b1c61c6921d466948a9ae6d4c710976b2f05824923f.json)

### 2026-12-26 14:54 JST RP2040 cores・Write競合方式の再検証

Pico (RP2040) の物理USBポート `1-1.2` を確認して、修正版 `-target=pico -scheduler=cores -serial=usb` のUF2を書き込んだ。最適化はデフォルト。TinyGoは `fix/rp2040-usb-bus-reset`、HEAD `019d456185ba701871ec2015ed868f3559ebfe3d`、追跡差分SHA-256 `effb5f342ccc3e06cbaee4157927c21b173ea123296f3ae01c891714335ded4d`。コンパイラは `tinygo version 0.46.0-dev-019d4561 windows/amd64 (go1.27.1, LLVM 22.1.4)`。試験リポジトリHEADは `b1f8b7ab06d3dacc751bcc65123021ace9f5ac39`、今回の試験コードは変更していない。Piのホストバイナリは Go 1.27.4 linux/arm64 で再ビルドし、SHA-256 は `330fd933d0a12626cd568c2f89c06850d9abfe7f878e544e1f66026f40de2114`。

ビルドマニフェストのBuildIDは `9013f724bddf497e0c1662dac3786b37abdae8935576c4f03bbc4b9e`、UF2のSHA-256は `3607b3ff9ff534ae234136661787cbcbe0635d5c8dc3cf6d6f27f0daf6609cc2`。UF2実体、ソース、コンパイラ、TinyGo差分をマニフェストと照合した。書き込み後は同一物理ポート上の `cafe:5a16`、`/dev/ttyACM0` を確認し、`udevadm settle` 後のアクセス権を確認した。通常1回と競合10回の各試行で、実機BuildIDがマニフェストと一致した。権限設定は変更していない。

実行順序はT16通常1回、T16競合1回、そのPASSとWrite呼び出し区間の重複を確認して追加9回。通常試験は **PASS 1/1** (14:54:09.430–14:54:09.649 JST)。class stop、Configuration/Interface/クラス準備/論理Halt/Remote Wakeupの初期化と再構成後のCDCエコーを確認した。競合試験は **PASS 10/10、NOT_TESTED 0、FAIL/ERROR/TIMEOUT 0**。全10回で試験用class stop callbackが単一 `CDC Write` 呼び出し区間内に入り、Reset後に旧writerデータ34フレーム=544 B/回、合計5,440 Bを試行nonceで識別した。旧データを受信しながらwriter終了を確認し、毎回 `Write` は1呼び出しで544 Bを返し、エラーなし。新しい16 Bエコーは10/10一致。`LIBUSB_ERROR_OVERFLOW` は再発しなかった。

下表のデバイス時刻はファームウェア起動後のtick (μs)、ホスト時刻はJST。両時計は同期していないため、相互の差分を遅延として解釈しない。各行とも旧データ544 B、`Write=544 B/errorなし`、新エコー一致。

| 競合試行 | デバイス Write開始 / class stop / Write終了 (μs) | ホスト Reset呼出開始 / 終了 (JST、14時) | 判定 |
| ---: | --- | --- | --- |
| 1 | 14083242 / 14087186 / 14254097 | 54:16.869765541 / 54:17.031748394 | PASS |
| 2 | 48837870 / 48844851 / 49026656 | 54:51.627121830 / 54:51.803773367 | PASS |
| 3 | 49077159 / 49084591 / 49250306 | 54:51.866693391 / 54:52.027892268 | PASS |
| 4 | 49301384 / 49308361 / 49474168 | 54:52.090646770 / 54:52.251750906 | PASS |
| 5 | 49519353 / 49530096 / 49710165 | 54:52.312416703 / 54:52.487748183 | PASS |
| 6 | 49757985 / 49762226 / 49942164 | 54:52.544349485 / 54:52.719767528 | PASS |
| 7 | 49987725 / 49996102 / 50162178 | 54:52.778186077 / 54:52.939749538 | PASS |
| 8 | 50215230 / 50222007 / 50406923 | 54:53.004380922 / 54:53.183760750 | PASS |
| 9 | 50455343 / 50462109 / 50642308 | 54:53.244506339 / 54:53.419758703 | PASS |
| 10 | 50689744 / 50693860 / 50862181 | 54:53.476035942 / 54:53.639763421 | PASS |

Write区間の長さは170.855–191.693 ms、class stopはWrite開始の3.944–10.743 ms後だった。これはAPI呼び出しとclass stop callbackの重複の証拠であり、CDC内部の個々の臨界処理とBus Reset IRQの同時実行までは計測していない。この内部競合の成否は **NOT_TESTED** として区別する。今回の11試行では状態不整合や通信復旧失敗は観測されなかった。正式100回反復試験の結果ではない。

- [通常CSV](results/t16-ring-block-prelim-20261226-145248/normal-csv/t16-v3-normal-20261226T145409.430793702+0900.csv) / [通常ログ](results/t16-ring-block-prelim-20261226-145248/normal.log)
- [競合初回CSV](results/t16-ring-block-prelim-20261226-145248/contention-first-csv/t16-v3-cdc-tx-reset-20261226T145416.832138940+0900.csv) / [初回ログ](results/t16-ring-block-prelim-20261226-145248/contention-first.log)
- [競合追加9回CSV](results/t16-ring-block-prelim-20261226-145248/contention-additional-csv/t16-v3-cdc-tx-reset-20261226T145451.587876841+0900.csv) / [追加ログ](results/t16-ring-block-prelim-20261226-145248/contention-additional.log)
- [ビルドマニフェスト・UF2・書込ログ](results/t16-ring-block-prelim-20261226-145248/) / [ホスト再ビルドログ](results/t16-ring-block-prelim-20261226-145248/build-host.log)
### 2026-12-26 18:05 JST RP2040 USB Bus Reset 正式反復試験の中断

正式試験をRP2040（Pico、物理USBポート `1-1.2`）で開始した。T16 tasks の100回を最初に実施し、**1回目PASS、2回目NOT_TESTED** で停止した。指定された中断条件に従い、残り98回、T16 cores、S1/S2の正式試験および他MCUの試験は実行していない。異常試行の再実行や自動修正は行っていない。

試験コードのHEADは `b1f8b7ab06d3dacc751bcc65123021ace9f5ac39`。TinyGoは `fix/rp2040-usb-bus-reset` のHEAD `019d456185ba701871ec2015ed868f3559ebfe3d`、追跡差分SHA-256 `effb5f342ccc3e06cbaee4157927c21b173ea123296f3ae01c891714335ded4d`。コンパイラは `tinygo version 0.46.0-dev-019d4561 windows/amd64 (go1.27.1、LLVM 22.1.4)`、コンパイラSHA-256は `c66cd7ea8af6cbc6f3c1728f5bad66c2f8249c6e76a79e5d706bcf272af985af`。ファームウェアは `-target=pico -scheduler=tasks -serial=usb`、最適化デフォルト、fixtureソースSHA-256 `750bd9e381e09a0c07ca70b51d61b198352e510e28cef7234623f30b13804dbd`。マニフェストBuildID `f7a80e5ceda59b154bd1e1e6161c742abe1d5e4c6cccdeaa43a4d80f`、UF2 SHA-256 `cb1c9ffe1d5d62d009810eabd05981fa289eea935918987a7e584d35498a91a1`。マニフェストとUF2実体のSHA-256を照合してからBOOTSEL `2e8a:0003` に書き込んだ。書き込み後は同一ポートの `cafe:5a16` と `/dev/ttyACM0` を確認した。各試行の実機BuildIDもマニフェストと一致した。

ホストは Raspberry Pi 3 Linux aarch64、Go 1.27.4で現在の `t16/pc` を再ビルドした。ホストバイナリSHA-256は `e44048079290c1686d2f1be13bb707317902c38409614f366a024fa786d10361`。実行コマンドは `sudo -n t16-pc -manifest <上記manifest> -port 1-1.2 -count 100 -out <新規CSVディレクトリ>`。18:05:33.928–18:05:34.360 JSTに2/100試行を完了し、集計は **PASS 1、FAIL 0、ERROR 0、TIMEOUT 0、NOT_TESTED 1**。ホスト終了コードは1。CSVには各項目、Reset呼び出し時刻、実機BuildID、スナップショットを保存した。

1回目はリセット前のRP2内部PID標本が `0x37`、再構成時が `0x07` でPID初期化を含め全必須項目PASS。2回目はリセット前からPID標本が `0x07`、再構成時も `0x07` だった。試験コードは旧bulk PID bit `0x30` がリセット前に立っている場合に限り初期化を判定するため、2回目は「old bulk PID state did not differ」としてPID項目をNOT_TESTEDにした。2回目もclass stop 1回、Configuration/Interface/クラス準備/論理Halt/Remote Wakeup/非EP0無効化、バッファ初期化、再構成後のCDCエコーは個別にPASSだった。今回のNOT_TESTEDはPIDの旧値を非初期状態にできなかった計測条件であり、PID初期化の実装不良やUSB通信障害を示すものではない。連続試行時のPID状態が初期値と一致し得るため、現行T16の通常試験では100回全ての試行にPID初期化判定を要求すると停止し得る。試験コードは変更していない。

- [CSV](results/formal-rp2040-20261226-180340/t16-tasks-normal-csv/t16-v3-normal-20261226T180533.927643820+0900.csv)（SHA-256 `559059b34b336857f30cc3be047a9a0e672ae47af848186f43eb5996f0182e51`）
- [実行ログ](results/formal-rp2040-20261226-180340/t16-tasks-normal.log) / [書込ログ](results/formal-rp2040-20261226-180340/flash-t16-tasks.log) / [マニフェスト](results/formal-rp2040-20261226-180340/t16-pico-tasks-f7a80e5ceda59b154bd1e1e6161c742abe1d5e4c6cccdeaa43a4d80f.json) / [TinyGo差分](results/formal-rp2040-20261226-180340/tinygo.diff)
### 2026-12-26 18:14–18:39 JST RP2040正式反復再開とユーザー指示による中断

PID事前条件を修正したホストをRaspberry Pi上のGo 1.27.4 linux/arm64で再ビルドした。ホスト `t16-pc` のSHA-256は `c4a4a7b6d2adc16dc521fe80c02f9eb6dcd5597495f47fbd5db334f3de02de67`。試験コードのHEADは `b1f8b7ab06d3dacc751bcc65123021ace9f5ac39`（既存の未コミットホスト修正を含む）。TinyGoは `fix/rp2040-usb-bus-reset`、HEAD `019d456185ba701871ec2015ed868f3559ebfe3d`、追跡差分SHA-256 `effb5f342ccc3e06cbaee4157927c21b173ea123296f3ae01c891714335ded4d`。コンパイラは `tinygo version 0.46.0-dev-019d4561 windows/amd64 (go1.27.1、LLVM 22.1.4)`、SHA-256 `c66cd7ea8af6cbc6f3c1728f5bad66c2f8249c6e76a79e5d706bcf272af985af`。最適化はデフォルト、`-target=pico -serial=usb`、schedulerは各manifestで明示した。物理USBポートは `1-1.2`。今回、TinyGo本体・試験コード・過去の試験結果を変更せず、Git操作やマイコン交換は行っていない。

| 試験 | 完了 / 予定 | 結果 | 実際の実行方法 |
| --- | ---: | --- | --- |
| T16 tasks PID確認 | 10/10 | PASS 10、PID事前条件PASS 10 | tasks UF2をBOOTSELで書き込み、`t16-pc -count 10` を1回実行。追加CDCエコーは0回が1試行、1回が9試行。 |
| T16 tasks 正式 | 100/100 | PASS 100、PID事前条件PASS 100 | 同じtasks UF2のまま `t16-pc -count 100`。追加CDCエコーは全試行で1回。 |
| T16 cores 通常 正式 | 100/100 | PASS 100、PID事前条件PASS 100 | 1200 baudで同一PicoをBOOTSELにし、cores UF2を書き込み、`t16-pc -count 100`。追加CDCエコーは0回が1試行、1回が99試行。 |
| T16 cores 競合 正式 | 100/100 | PASS 100、NOT_TESTED 0 | 同じcores UF2のまま、`t16-pc -count 1 -cdc-tx-reset` を100回、毎回総合PASSを確認して継続。各回でWrite区間とclass stop callbackの重なり、544 BのWrite正常終了、新エコー一致を確認。 |
| S1 cores 正式 | 68/100 | 試行PASS 68、残り32未実施。実行全体はユーザー指示でABORTED | 1024 B条件。各試行の前に1200 baudでBOOTSELへ移し、同じUF2をハッシュ照合して再書き込み。`s1-host -port /dev/ttyACM0 -size 1024` を1回ずつ実行。全68回で受信1024 B、SHA-256一致。 |
| S1 tasks、S2 tasks/cores 各3条件 | 0/100（各条件） | 未実施 | S1 cores中断後は開始していない。 |

T16 tasks firmwareのBuildIDは `f7a80e5ceda59b154bd1e1e6161c742abe1d5e4c6cccdeaa43a4d80f`、UF2 SHA-256は `cb1c9ffe1d5d62d009810eabd05981fa289eea935918987a7e584d35498a91a1`。T16 coresのBuildIDは `9013f724bddf497e0c1662dac3786b37abdae8935576c4f03bbc4b9e`、UF2 SHA-256は `3607b3ff9ff534ae234136661787cbcbe0635d5c8dc3cf6d6f27f0daf6609cc2`。いずれも書き込み前にmanifestとUF2実体を照合し、起動後の実機BuildIDをT16の各試行で照合した。S1 cores UF2 SHA-256は `cabc0a48d834af9e65f91847a884f98a9df870f2dab1a7e81e319c70f19b695b` でmanifestと一致。S1ホストバイナリSHA-256は `75bdfd2bfb826b2b1d1ecd455b6c62f097cd05971cf03198b3044866e5a38b06`。S1の各起動後は同じ物理ポートの `2e8a:000a` とttyの読み書き権限を確認した。S1 firmwareは1試行後に待機し続ける構成のため、各試行ごとに再起動を要し、利用可能な確認済み経路としてBOOTSELへの1200 baud要求と同一UF2の再書き込みを使用した。USBハブ電源やPiのネットワークには触れていない。

T16 tasks確認は18:15:09.195–18:15:11.388 JST、正式は18:15:31.318–18:15:53.465 JST。T16 cores通常は18:17:03.225–18:17:25.544 JST、競合は18:17:49.847–18:18:25.488 JSTの各単発試行を100回。S1 coresの完了試行は18:19:31.858–18:39:09.092 JST。ユーザーの中断指示を受け、進行中の遠隔シェルを停止した。停止直後に68回目までの終了コード0とPASSの個別ログ・一覧CSVを確認し、69回目のログがなく、試験プロセスも残っていないことを確認した。S1の集約ログは停止時に66回目までしか出力されなかったため、67・68回目の根拠は個別ログ、statusファイル、一覧CSVにある。中断後の試行は実施していない。現在のPicoは同じポートでS1 firmware `2e8a:000a` の待機状態。RP2040全体の正式試験は未完了であり、RP2350/RA4M1への交換・試験は行っていない。

- [実行データ保存先](results/formal-rp2040-resume-20261226-1814/)：T16の4群のCSVと実行ログ、T16競合100件の一覧CSV、S1 coresの68件の個別ログ・statusと[一覧CSV](results/formal-rp2040-resume-20261226-1814/s1-cores-index.csv)を保存。S1一覧CSV SHA-256は `790577d7a6ab4e3e47e14db631262c64a8482995a5e11be687df684e8a50298c`。
- [T16 tasks確認CSV](results/formal-rp2040-resume-20261226-1814/t16-tasks-qualification-csv/t16-v3-normal-20261226T181509.195218638+0900.csv) / [T16 tasks正式CSV](results/formal-rp2040-resume-20261226-1814/t16-tasks-formal-csv/t16-v3-normal-20261226T181531.318397929+0900.csv) / [T16 cores通常CSV](results/formal-rp2040-resume-20261226-1814/t16-cores-formal-csv/t16-v3-normal-20261226T181703.225232104+0900.csv)
- [T16 cores競合一覧CSV](results/formal-rp2040-resume-20261226-1814/t16-cores-contention-index.csv) / [競合の個別CSV保存先](results/formal-rp2040-resume-20261226-1814/t16-cores-contention-csv/) / [S1 cores 68回目ログ](results/formal-rp2040-resume-20261226-1814/logs/s1-cores-068.log)
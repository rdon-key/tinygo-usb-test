# T13 — Bulk OUT ZLP 受信

Raspberry Pi（Linux）のlibusbからPicoのFull-Speed Bulk OUTへ転送し、TinyGoの受信ハンドラが
ZLPを含む各パケットについて1回呼ばれるかを調べる。1巡は次の7試行。

| 試行 | Bulk OUTの要求長（B） | 期待する呼び出し回数 | 期待する受信長（順序どおり、B） |
| --- | --- | ---: | --- |
| 1 | 1 | 1 | `[1]` |
| 2 | 63 | 1 | `[63]` |
| 3 | 64 | 1 | `[64]` |
| 4 | 0 | 1 | `[0]` |
| 5 | 64 → 0 | 2 | `[64 0]` |
| 6 | 0 → 0 | 2 | `[0 0]` |
| 7 | 0 → 1 | 2 | `[0 1]` |

各0 Bは、長さ0を指定した独立の `libusb_bulk_transfer` 呼び出しで送る。
64 B転送の末尾への自動ZLP付加は無効。連続転送は直前の転送が完了したら次を発行し、
間に待機や結果取得を挟まない。回数と長さの列は同じUSB接続のEP0で読み出す。
[libusbのZLP仕様](https://libusb.sourceforge.io/api-1.0/libusb_caveats.html#zlp)

- **PASS** — 全Bulk OUTが要求長で完了し、EP0から取得した呼び出し回数と長さの列が期待値と一致した。
- **FAIL** — Bulk OUTが短く完了した、受信記録が不正だった、または回数・長さ・順序のいずれかが異なった。
  正常に取得した記録の不一致はCSVに残して次の試行へ進む。
- **TIMEOUT** — Bulk OUTまたはEP0がlibusbに指定した期限内に完了しなかった。
- **ERROR** — その他のlibusbやホスト側のエラー。転送やプロトコルのエラー後は試行を打ち切る。
- **ABORTED** — Ctrl+CやSIGTERMによる中断で試行を完了できなかった。

全試行がPASSのときだけ実行全体をPASSとする。各Bulk OUTの期限は2秒、各EP0要求は5秒。
中断は進行中の同期転送が完了またはタイムアウトした時点で処理する。

## RP2040の実機結果

2026-12-15 23:45:08 JSTにRaspberry Piの一般ユーザーで100周を実行した。
**700/700 PASS**（各パターン100件、FAIL・TIMEOUT・ERROR・ABORTEDはいずれも0、所要1.371秒）。
ホストはLinux ARM64、Go 1.27.4、libusb 1.0.28。USB IDは `CAFE:5A13`、デバイスノードは
`root:plugdev`・`0660`。Piの原本と保存したCSVのSHA-256は一致した。
[RP2040の結果CSV](evidence/t13-rp2040-100-sweeps-20261215.csv)

```text
f10a0de52b149e023893755221e1144b72593ab2dc23af3ecd250f41ce8642ed
```

## 1. WindowsでUF2をビルドして転送する

Windows PowerShellでリポジトリのルートから実行する。Windows側には
TinyGo `0.46.0-dev` とOpenSSHの `ssh.exe`・`scp.exe` が必要。
スクリプトは既定で隣のTinyGoチェックアウトの `build/tinygo.exe` を使用する。
別の場所にある場合は `-TinyGo C:\path\to\tinygo.exe` を指定する。

```powershell
.\t13\build-transfer.ps1 -PiHost 192.0.2.52 -PiUser user
```

`192.0.2.52` と `user` は実際のPiのIPアドレスとSSHユーザー名に置き換える。
初回接続でホスト鍵を確認する場合は、Pi側の
`ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` の結果と照合する。
照合済みの鍵を別のknown_hostsファイルに保存している場合は `-KnownHosts` で指定できる。
`-PiHost` と `-PiUser` は環境変数 `PI_HOST` と `PI_USER` でも指定できる。
`-BuildOnly` を指定するとローカルにバンドルを作成できる。
スクリプトは `-target=pico -serial=none -scheduler=tasks` でビルドし、UF2、Goのホストソース、
Pi用のスクリプト、TinyGoのバージョン、UF2のSHA-256をまとめる。
SCPの転送先は `~/cdctest/t13-runs/t13-日時-ID/`。実際のディレクトリ名は転送後に表示される。
スクリプトは転送後にPiで `sha256sum -c SHA256SUMS` を実行する。

別途SCPする場合は、Windowsの `build` ディレクトリから次を実行する。
`t13-日時-ID` は実際のバンドル名に置き換える。

```powershell
ssh user@192.0.2.52 'mkdir -p cdctest/t13-runs'
scp -r ./t13-日時-ID user@192.0.2.52:cdctest/t13-runs/
```

## 2. Raspberry Piで依存パッケージを導入してホストをビルドする

Raspberry Pi OSまたはDebian上で、Go 1.20以上を使用する。
スクリプトは `PATH` または `/usr/local/go/bin/go` にある対応版を優先する。
対応版がなく、APTの `golang-go` が要件を満たす場合はセットアップ時に導入する。
公式配布物からGoを導入する場合は `dpkg --print-architecture` を確認し、
64ビットOS（`arm64`）にはLinux ARM64用、32ビットOS（`armhf`）にはLinux ARM用の公式配布物を使う。
配布ページのSHA-256と照合してからインストールする。[Goの配布物](https://go.dev/dl/) [Goのインストール手順](https://go.dev/doc/install)

Debianの標準 `golang-go` はTrixieでは要件を満たす。Bookwormの標準版はGo 1.19なので、
要件を満たす既存のGoまたは公式配布物を使う。[DebianのGoパッケージ](https://packages.debian.org/search?keywords=golang-go)

```sh
cd ~/cdctest/t13-runs/t13-日時-ID
bash setup-pi.sh
```

`setup-pi.sh` は `build-essential`、`pkg-config`、`libusb-1.0-0-dev`、`usbutils`、
`util-linux`、`udev` をAPTで導入する。続いてGo＋cgoで単体テストを実行し、Linuxネイティブの
`./t13-pc` をビルドして、下記のUSB権限を設定する。ビルドだけをやり直す場合は
`bash setup-pi.sh --build-only`、権限設定だけを行う場合は `bash setup-pi.sh --usb-only` を使う。
Pi側にTinyGoやLLVMを導入する必要はない。

### USBデバイスの権限

セットアップは試験を実行する一般ユーザーで起動する。管理操作にはスクリプト内で `sudo` を使う。
udevルール `/etc/udev/rules.d/72-cdctest-t13.rules` はUSBデバイス `CAFE:5A13` のノードだけを
`root:plugdev`、モード `0660` にする。セットアップは接続済みの同じUSB IDにもルールを適用する。
初めて `plugdev` に追加された場合は、SSHをつなぎ直すかログインし直して `id -nG` で所属を確認する。

権限設定を再実行すると、バンドル内の `results/`、`results-sudo/`、ホストを直接実行したときの
既定の保存先 `t13/results/` にある
root所有の `t13-*.csv` とroot所有の結果ディレクトリを、実行ユーザーの所有に戻す。
rootのみがアクセスできる親ディレクトリ `t13/` がある場合は、その所有者も戻す。
古いバンドルにも同じ修正が必要な場合は、そのバンドルで最新の権限設定を実行する。

## 3. Picoに書き込み、7パターンを実行する

試験対象のPicoを1台だけ接続する。BOOTSELを押しながらPiにUSBデータケーブルを接続し、
`lsblk` で自動マウントされた `RPI-RP2` の実際のパスを確認する。
下のパスは例なので、確認したマウント先を `--mount` に指定する。

```sh
lsblk -o NAME,LABEL,MOUNTPOINTS
bash flash-test-pi.sh --mount /media/user/RPI-RP2 --count 1
```

スクリプトはUF2のSHA-256、BOOTSELのボードIDとマウントを検証してから書き込む。
BOOTSELのマウント解除と、試験用USB ID `CAFE:5A13` での列挙を待ってテストを開始する。
すでに今回のUF2を書き込んである場合は `bash flash-test-pi.sh --test-only --count 1` で再試行する。

接続済みのT13ファームウェアで100周（700試行）を確認するには、一般ユーザーで実行する。

```sh
id -nG
lsusb -d cafe:5a13
bash flash-test-pi.sh --test-only --count 100
```

`LIBUSB_ERROR_ACCESS` が出た場合は、`lsusb` のBus/Device番号に対応する
`/dev/bus/usb/BBB/DDD` が `root:plugdev`・`0660` で、現在のセッションが `plugdev` に所属することを確認する。

`--count 1` は7試行を1巡する。Nを指定するとN巡し、0でCtrl+Cまで継続する。
CSVはバンドル内の `results/` に毎回別のファイルとして保存され、実行終了時にパスが表示される。
CSVの `callback_count=0` と `received=[]` は、受信ハンドラの呼び出しが0回だったという測定値。
受信記録を取得できなかった試行では両列が空欄になる。

GP28は500 msごとに反転するハートビート。外付けLEDを使う場合は極性と電流制限抵抗を確認する。
GP14・GP15・GP26・GP27は使用しない。

## RA4M1（Arduino UNO R4 WiFi）

Windowsから `-Target arduino-uno-r4-wifi` を指定すると、`-serial=usb -scheduler=tasks` で
`t13-ra4m1.bin` をビルドして `~/cdctest/t13-runs/t13-ra4m1-日時-ID/` へ転送する。
TinyGoのRA4M1 USBドライバーは `serial.usb` が必要で、この設定ではP4_08がUSB-CをRA4M1側に
切り替える。T13は起動時のUSBをいったん切断し、250 ms後に共通のVendor Specific記述子を登録して再接続する。
ハートビートはUNOの内蔵L LED（D13、500 msごとに反転）。

```powershell
.\t13\build-transfer.ps1 -Target arduino-uno-r4-wifi -PiHost 192.0.2.52 -PiUser user
```

Piでは既存のGo＋libusbと `CAFE:5A13` 用udevルールを再利用する。
`setup-pi.sh --ra4m1-tools` はArduino公式の `bossac 1.9.1-arduino7` を取得し、配布元のSHA-256を確認して
バンドルの `tools/` に置く。この版はArduinoCore-renesasが指定する版で、Debianの `bossa-cli 1.9.1`
とは別のビルド。USB経由の転送は公式の `-U -e -w ... -R` を使用する。PiにTinyGoやLLVMは不要。
[Arduinoの配布インデックス](https://downloads.arduino.cc/packages/package_index.json)
[ArduinoCore-renesasの書き込み設定](https://raw.githubusercontent.com/arduino/ArduinoCore-renesas/main/platform.txt)

```sh
cd ~/cdctest/t13-runs/t13-ra4m1-日時-ID
bash setup-pi.sh --build-only
bash setup-pi.sh --ra4m1-tools
vcgencmd get_throttled
lsusb
ls -l /dev/serial/by-id/
```

UNOのRESETを素早く2回押してブートローダーに入れる。2026-12-16のPiでは、1200 bpsに設定して
DTRを下げる方法でもブートローダーへの移行を確認した。
切り替え前後の `lsusb` とシリアルノードの実測値を以下に示す。

| 状態 | USB ID / Bus・Device | `/dev/serial/by-id/` の名前 | 実デバイスと権限 |
| --- | --- | --- | --- |
| 切り替え前 | `2341:1002` / 001・009 | `usb-Arduino_UNO_R4_WiFi-if00` | `/dev/ttyACM0`、`root:dialout`・`0660` |
| 切り替え後 | `2341:1002` / 001・010 | `usb-Arduino_UNO_WiFi_R4_CMSIS-DAP_80456B7E569C-if01` | `/dev/ttyACM0`、`root:plugdev`・`0660`（ACLあり） |

`user` は `dialout` と `plugdev` の両方に所属し、一般ユーザーのまま切り替え後の
`bossac -i` が成功した。DTR操作時は `EPIPE` が返ったが、後続の列挙と応答で切り替えを確認できた。
取得したバージョンはArduino SAM-BA extended 2.0。表示された `nRF52840-QIAA` は
ArduinoのRenesasブートローダーがBOSSA互換用に返す固定文字列。
[Renesasブートローダーの識別応答](https://github.com/arduino/arduino-renesas-bootloader/blob/main/src/bossa.c#L211-L223)

`2341:1002` はESP32-S3のブリッジが表示することもあるため、IDだけでブートローダー状態を判定しない。
Arduinoの定義にはネイティブUSB側の `2341:006D` もある。再列挙すると `ttyACM` の番号が変わり得るため、
その場で確認したパスを指定する。試験用ファームウェアの定常状態は `CAFE:5A13` のVendor Specificのみで、
試験にシリアルポートは使わない。
[ArduinoのRESET手順](https://support.arduino.cc/hc/en-us/articles/5779192727068-Reset-your-board)
[UNO R4 WiFiのUSB ID定義](https://raw.githubusercontent.com/arduino/ArduinoCore-renesas/main/boards.txt)

Piで `get_throttled` は `0x50005` を記録した。bit 0・2は測定時の低電圧とスロットリング、
bit 16・18は発生履歴を示す。書き込み前にPi側の電源状態を再確認する。
[Raspberry Piのビット定義](https://www.raspberrypi.com/documentation/computers/os.html#get_throttled)

`--check` は接続先、ファームウェアのSHA-256、シリアルアクセス権を確認し、`bossac -i` で
ブートローダーの情報を取得する。`--flash` は確認後に消去・書き込み・リセットを実行し、
`CAFE:5A13` が列挙されてから既存ホストで7試行を1巡する。CSVはバンドル内の `results/` に保存する。

```sh
bash flash-test-ra4m1.sh --check --port /dev/ttyACM0
bash flash-test-ra4m1.sh --flash --port /dev/ttyACM0 --count 1
```

### RA4M1の実機結果

Arduino UNO R4 WiFiで2026-12-16 00:19:58 JST（修正前）と00:34:16 JST（修正後）に、
それぞれ100周（7パターン×100試行）を実行した。RA4M1の修正前はTinyGo `9065448c`、修正後は
同リビジョンの `fix/ra4m1-usb-out-zlp` 作業ツリーで `src/machine/machine_ra4m1_usb.go` の
`usbReceive()` のコールバック条件から `n > 0 &&` を取り除いたビルドを使用した。
ターゲットは `arduino-uno-r4-wifi`、ビルド条件は `-serial=usb -scheduler=tasks`。
RA4M1の前後で同じホストバイナリを使用し、T13の転送パターンと判定条件も共通とした。

| 実機 | PASS / 試行数 | FAIL | TIMEOUT | ERROR | ABORTED | CSV |
| --- | ---: | ---: | ---: | ---: | ---: | --- |
| RP2040（Pico） | 700/700 | 0 | 0 | 0 | 0 | [RP2040](evidence/t13-rp2040-100-sweeps-20261215.csv) |
| RA4M1 修正前 | 300/700 | 400 | 0 | 0 | 0 | [修正前](evidence/t13-ra4m1-before-fix-100-sweeps-20261216.csv) |
| RA4M1 修正後 | 700/700 | 0 | 0 | 0 | 0 | [修正後](evidence/t13-ra4m1-after-fix-100-sweeps-20261216.csv) |

RA4M1では前後ともすべてのBulk OUTが要求長で完了した。修正前は、ZLPを含むCase 4〜7で
EP0の記録から長さ0のコールバックが欠け、各100件がFAILだった。修正後は長さ0を含めて
コールバック回数と受信長の順序が全試行で期待値と一致した。

| Case | Bulk OUT（B） | 修正前の回数・受信長（B） | 修正後の回数・受信長（B） | PASS（修正前 → 修正後） |
| --- | --- | --- | --- | ---: |
| 1 | `[1]` | 1回 `[1]` | 1回 `[1]` | 100 → 100 |
| 2 | `[63]` | 1回 `[63]` | 1回 `[63]` | 100 → 100 |
| 3 | `[64]` | 1回 `[64]` | 1回 `[64]` | 100 → 100 |
| 4 | `[0]` | 0回 `[]` | 1回 `[0]` | 0 → 100 |
| 5 | `[64, 0]` | 1回 `[64]` | 2回 `[64, 0]` | 0 → 100 |
| 6 | `[0, 0]` | 0回 `[]` | 2回 `[0, 0]` | 0 → 100 |
| 7 | `[0, 1]` | 1回 `[1]` | 2回 `[0, 1]` | 0 → 100 |

RA4M1の両CSVはPi上の原本とSHA-256が一致した。

```text
6d8d19638e4bdbb28ddbf9e0a8dc4fa26d974bb265ff037f2b08c704893bee0e  t13-ra4m1-before-fix-100-sweeps-20261216.csv
2dde78318787237d6f43ae5c6db2aabd5ada84526c967a52e68529922731cdb5  t13-ra4m1-after-fix-100-sweeps-20261216.csv
```

## 共通プロトコル

RP2040とRA4M1の試験用ファームウェアは次のUSBインターフェースとEP0応答を共用する。
RP2350・ESP32-S3のファームウェアも同じインターフェースと応答を実装すれば、
同じホストバイナリで7試行と判定を実行できる。別のUSB IDを使う場合は、実際の値を
`-vid 0xVVVV -pid 0xPPPP` に指定する。RP2350・ESP32-S3への移植は今後の作業。
ESP32-S3ではプログラム可能なUSB OTGのデバイス側を使用する。

- Full-Speedの有効なUSB構成で、インターフェース0の代替設定0はVendor Specific、
  Bulk OUTは `0x01`、最大パケット長は64 B。
- インターフェース宛てのVendor IN要求（`bmRequestType=0xC1`、`wIndex=0`）で記録を取得する。
  `bRequest=0x51` は記録を消去して `wValue` を試行IDに設定し、`0x52` は同じIDの記録を返す。
- 応答は24 B。先頭4 Bは `T13A`、続く2 Bは試行ID、2 Bは呼び出し回数（ともにlittle endian）。
  残り16 Bに先頭16回の受信長を順に格納する。呼び出し回数の検査で16回を超えた場合も検出する。
- PicoのUSB IRQは同時に保留中のSETUPをBulk OUT完了より先に処理する。ホストは最後のBulk OUT後、
  EP0の取得要求を2回発行して後の応答を判定に使う。その間もファームウェアの記録は継続する。

この試験はlibusbの完了結果とTinyGoのコールバック記録を突き合わせる。波形やバス上の
パケットの確認には別途USBアナライザーが必要。

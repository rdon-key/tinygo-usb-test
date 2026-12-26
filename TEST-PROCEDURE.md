# USB試験 共通実行手順

この手順書は現存する試験の操作場所、機材確認、成果物の保存方法を定める。T15のRP2向け4組を除く91構成に対応する。対応条件とビルド根拠は[TEST-COMPATIBILITY.md](TEST-COMPATIBILITY.md)を参照する。試験固有の刺激・判定・コマンドは下表の個別手順書を上から読む。実機の実行記録ではない。コマンドの例に示すポート、マウント先、バイナリ名は実行直前に確認して置き換える。既存の試験結果は上書きしない。

## 試験一覧と現時点の実行可否

「可能」は機材・権限の確認状況であり、ビルド成功や試験成功を意味しない。過去の記録ではPicoをPiの物理ポート`1-1.2`で使用した。実行時は接続状態を再確認し、ボード交換後は識別をやり直す。

| ID | 目的 | 対応マイコン・scheduler | 必要機材 | 現時点の実行可否 | 手順 |
| --- | --- | --- | --- | --- | --- |
| T0 | CDCから外部LEDを順に点灯 | RP2040/RP2350 tasks/cores、RA4M1 tasks | RP2: GP14/15/26/27/28、UNO: D2/D3/D4/D5・内蔵D13、USBケーブル | Pico接続確認。他ボード・新構成は実機未確認 | [T0](t0/TEST-PROCEDURE.md) |
| T1 | CDC PING/PONG | RP2040/RP2350 tasks/cores、RA4M1 tasks | RP2: GP14/15/26/27/28、UNO: D2/D3/D4/D5・内蔵D13、USBケーブル | Pico接続確認。他ボード・新構成は実機未確認 | [T1](t1/TEST-PROCEDURE.md) |
| T2 | ペイロード境界とCRC | RP2040/RP2350 tasks/cores、RA4M1 tasks | RP2: GP14/15/26/27/28、UNO: D2/D3/D4/D5・内蔵D13、USBケーブル | Pico接続確認。他ボード・新構成は実機未確認 | [T2](t2/TEST-PROCEDURE.md) |
| T3 | バースト転送順序 | RP2040/RP2350 tasks/cores、RA4M1 tasks | RP2: GP14/15/26/27/28、UNO: D2/D3/D4/D5・内蔵D13、USBケーブル | Pico接続確認。他ボード・新構成は実機未確認 | [T3](t3/TEST-PROCEDURE.md) |
| T4 | 双方向同時転送 | RP2040/RP2350 tasks/cores、RA4M1 tasks | RP2: GP14/15/26/27/28、UNO: D2/D3/D4/D5・内蔵D13、USBケーブル | Pico接続確認。他ボード・新構成は実機未確認 | [T4](t4/TEST-PROCEDURE.md) |
| T5 | 複数CDC writerのフレーム完全性 | RP2040/RP2350 tasks/cores、RA4M1 tasks | RP2: GP14/15/26/27/28、UNO: D2/D3/D4/D5・内蔵D13、USBケーブル | Pico接続確認。他ボード・新構成は実機未確認 | [T5](t5/TEST-PROCEDURE.md) |
| T6 | ホストのCDCポート再オープン | RP2040/RP2350 tasks/cores、RA4M1 tasks | RP2: GP14/15/26/27/28、UNO: D2/D3/D4/D5・内蔵D13、USBケーブル | Pico接続確認。他ボード・新構成は実機未確認 | [T6](t6/TEST-PROCEDURE.md) |
| T7 | アイドル時のソフトウェアDetach/Attach | RP2040/RP2350 tasks/cores、RA4M1 tasks | RP2: GP14/15/26/27/28、UNO: D2/D3/D4/D5・内蔵D13、USBケーブル | Pico接続確認。他ボード・新構成は実機未確認 | [T7](t7/TEST-PROCEDURE.md) |
| T8 | 受信中のソフトウェアDetach/Attach | RP2040/RP2350 tasks/cores、RA4M1 tasks | RP2: GP14/15/26/27/28、UNO: D2/D3/D4/D5・内蔵D13、USBケーブル | Pico接続確認。他ボード・新構成は実機未確認 | [T8](t8/TEST-PROCEDURE.md) |
| T9 | 送信中のソフトウェアDetach/Attach | RP2040/RP2350 tasks/cores、RA4M1 tasks | RP2: GP14/15/26/27/28、UNO: D2/D3/D4/D5・内蔵D13、USBケーブル | Pico接続確認。他ボード・新構成は実機未確認 | [T9](t9/TEST-PROCEDURE.md) |
| T10 | 双方向通信とscheduler負荷下のDetach/Attach | RP2040/RP2350 tasks/cores、RA4M1 tasks | RP2: GP14/15/26/27/28、UNO: D2/D3/D4/D5・内蔵D13、USBケーブル | Pico接続確認。他ボード・新構成は実機未確認 | [T10](t10/TEST-PROCEDURE.md) |
| T11 | 物理VBUS遮断・復帰 | RP2040/RP2350 tasks/cores、RA4M1 tasks | RP2: GP14/15/26/27/28、UNO: D2/D3/D4/D5・内蔵D13、USBケーブル、独立VBUSハブ | **不可**：専用ハブ・電圧確認・`uhubctl`未確認 | [T11](t11/TEST-PROCEDURE.md) |
| T12 | 読み出し休止後の受信長とSHA-256 | RP2040/RP2350 tasks/cores、RA4M1 tasks | Pico、LED。元のv2比較にはTinyGo 0.43.0 | Pico接続確認。他ボード・新構成は実機未確認 | [T12](t12/TEST-PROCEDURE.md) |
| T13 | Bulk OUT ZLP受信callback | RP2040/RP2350 tasks/cores、RA4M1 tasks | PicoまたはUNO R4 WiFi、libusb。RA4M1には対応TinyGo・bossac | Pico接続確認。他ボード・新構成は実機未確認 | [T13](t13/TEST-PROCEDURE.md) |
| T14 | 再構成・Reset後のendpoint転送 | RP2040/RP2350 tasks/cores、RA4M1 tasks | 対象ボード、libusb。RA4M1には対応TinyGo・bossac | Pico接続確認。他ボード・新構成は実機未確認 | [T14](t14/TEST-PROCEDURE.md) |
| T15 | RA4M1の構成失敗からの復旧 | RA4M1 tasks | UNO R4 WiFi、PyUSB、bossac、対応TinyGo | ボード未接続・bossacコマンド未確認 | [T15](t15/TEST-PROCEDURE.md) |
| T16 | Bus Reset状態初期化とCDC復旧 | RP2040/RP2350 tasks/cores、RA4M1 tasks | 対象ボード、libusb、対応TinyGo | Pico接続確認。他ボード・新構成は実機未確認 | [T16](t16/TEST-PROCEDURE.md) |
| S1 | 固定休止後のCDC受信欠落 | RP2040/RP2350 tasks/cores、RA4M1 tasks | Pico、再起動手段。元の再現にはTinyGo 0.43.0 | Pico接続確認。他ボード・新構成は実機未確認 | [S1](s1/TEST-PROCEDURE.md) |
| S2 | RingBuffer競合時の受信完全性 | RP2040/RP2350 tasks/cores、RA4M1 tasks、M5Stamp S3A（既存） | 対象ボード、再起動手段 | Pico接続確認。他ボード・新構成は実機未確認 | [S2](s2/TEST-PROCEDURE.md) |

## 1. 機材・ソフトウェアと作業場所

- Windows開発PC：このリポジトリ `C:\Users\user\work\tinygo-usb-test`、TinyGoソース `C:\Users\user\work\tinygo`、Go、PowerShell、OpenSSH (`ssh`/`scp`)、必要な場合はLLVM/ClangとGNU Make。開発版TinyGoの既存実行ファイルは `..\tinygo\build\tinygo.exe`。既存の差分を含むコンパイラを使う場合は、その版・ソース・差分・ハッシュを記録する。
- Raspberry Pi 3：`ssh user@192.168.0.52`、Linux aarch64、作業ルート `/home/user/cdctest`。確認済みはGo 1.27.4 (`/usr/local/go/bin/go`)、TinyGo 0.44.0 (`/usr/local/bin/tinygo`)、libusb 1.0.28開発ファイル、PyUSB 1.2.1.post2、`make`、`lsusb`、`udevadm`、`lsblk`、`findmnt`。接続状態・版は実行日に再確認する。
- USBデータケーブル、対象ボード、必要なLED/抵抗またはボード内蔵LED。Pico/Pico 2のGP28とUNOの内蔵D13は心拍専用。T0～T11のUNO外部status LEDはD2/D3/D4/D5へ接続する。心拍はUSB通信の正常性を証明しない。T11だけは対象ポートだけのVBUSを切れる外付けハブと測定器が必要。Pi内蔵ハブの電源はネットワークと共有され得るため操作しない。
- T13/T14/T16のLinuxホストはCコンパイラ、`pkg-config`、libusb開発ファイルとUSBノードへの権限が必要。T15はPyUSB/`libusb`、UNO R4 WiFi用`bossac`が必要。権限、udev、サービスをこの手順で変更しない。

## 2. Windowsでソースとコンパイラを確認

PowerShellで実行する。開発版を使う試験はソースツリーと実行ファイルの組合せを固定する。91構成の静的ビルドではWindowsのTinyGo開発版を使用した。過去の安定版や不具合再現版を使う場合は、版と結果を分けて記録する。元の不具合比較に0.43.0等が必要な試験は、その版を別途用意する。版の異なる結果を同一条件として集計しない。

```powershell
cd C:\Users\user\work\tinygo-usb-test
go version
& ..\tinygo\build\tinygo.exe version
Get-FileHash ..\tinygo\build\tinygo.exe -Algorithm SHA256
```

TinyGoコンパイラを**新規に作る必要がある場合だけ**、対象TinyGoの[BUILDING.md](../tinygo/BUILDING.md)と`GNUmakefile`に従い、対応するGo・LLVM 22・Clang・LLD・GNU Makeを用意する。静的ビルドの標準手順はTinyGoルートで`make llvm-source`、`make llvm-build`、`make tinygo`、出力は`build/tinygo`（Windowsは`build/tinygo.exe`）。既存のLLVMビルドを使う場合でも`llvm-config`とリンク設定を確認する。Windowsでの新規ビルドとLLVM依存の準備は今回未実行であり、コマンド成功は未確認。既存exeの再利用時はビルドしたと記録しない。

## 3. Raspberry Piへの接続・転送

Windows PowerShellから接続する。最初にPi上の保存先を作り、個別手順の対象ディレクトリだけを転送する。過去の`results/`を含むディレクトリを上書きしないため、必要なソースとREADMEを選んで転送する。以下はT1の例で、実行する試験IDに置き換える。

```powershell
cd C:\Users\user\work\tinygo-usb-test
ssh user@192.168.0.52 'mkdir -p /home/user/cdctest/internal/testboard /home/user/cdctest/internal/hostusb /home/user/cdctest/t1/firmware /home/user/cdctest/t1/pc /home/user/cdctest/build'
scp .\go.mod user@192.168.0.52:/home/user/cdctest/
scp .\internal\testboard\*.go user@192.168.0.52:/home/user/cdctest/internal/testboard/
scp .\internal\hostusb\*.go user@192.168.0.52:/home/user/cdctest/internal/hostusb/
scp .\t1\firmware\main.go user@192.168.0.52:/home/user/cdctest/t1/firmware/
scp .\t1\pc\*.go user@192.168.0.52:/home/user/cdctest/t1/pc/
scp .\t1\README.md user@192.168.0.52:/home/user/cdctest/t1/
```

T0～T11のfirmwareとホストはroot `go.mod`および`internal/testboard`/`internal/hostusb`を使う。ホストをPiでビルドする前に同じ版の共通ソースを転送する。T12～T16/S1/S2は各試験の`go.mod`、firmware/hostの全ソース、ビルド・flash scriptも必要。`scp -r .\t16\firmware .\t16\pc user@192.168.0.52:/home/user/cdctest/t16/`のように対象のソースディレクトリだけを指定する。Windowsで作ったUF2/BINとmanifestは、Piに新規作成した実行用ディレクトリへ転送する。

```powershell
ssh user@192.168.0.52 'mkdir -p /home/user/cdctest/build/manual-run'
scp .\build\t16\*.uf2 .\build\t16\*.json user@192.168.0.52:/home/user/cdctest/build/manual-run/
Get-FileHash .\build\t16\YOUR-FIRMWARE.uf2 -Algorithm SHA256
ssh user@192.168.0.52 'sha256sum /home/user/cdctest/build/manual-run/YOUR-FIRMWARE.uf2'
```

ファイル名は実際の生成名に置き換える。ハッシュが異なれば書き込まない。ssh/scpによる転送は通信路の確認であり、ターゲットの識別を兼ねない。

## 4. ファームウェアとホストのビルド

Pi上で安定版TinyGoを使う試験の一例。各試験の`-target`、`-scheduler`、`-serial`、ソースパスは個別手順を優先する。`-opt`を指定しなければデフォルト最適化。ビルドの成功と書き込みの成功は別に確認する。

```sh
ssh user@192.168.0.52
cd /home/user/cdctest
/usr/local/bin/tinygo version
/usr/local/go/bin/go version
mkdir -p build
/usr/local/bin/tinygo build -target=pico -scheduler=tasks -o build/t1-pico.uf2 ./t1/firmware/main.go
/usr/local/go/bin/go build -o build/t1-pc ./t1/pc
sha256sum build/t1-pico.uf2 build/t1-pc
```

RA4M1構成では`-target=arduino-uno-r4-wifi -scheduler=tasks -serial=usb`を指定する。開発版TinyGoを使う場合はWindowsで対応するコンパイラを使ってビルドし、manifestと共に転送する。Linux用ホスト実行ファイルはPi上でソースからビルドする。WindowsのGoバイナリをPiで実行しない。

## 5. MCU識別、書き込み、再列挙

書き込み前に**物理ポートとボード**を確認する。Pico/Pico 2はBOOTSELへ入れ、`lsusb`、`lsusb -t`、`lsblk -o NAME,LABEL,MOUNTPOINTS`、`findmnt`、`udevadm info --query=path --name /dev/sdX1`で同じ経路か確認する。PicoのBOOTSEL例は`2e8a:0003`/`RPI-RP2`、Pico 2のボリューム名は`RP2350`。UNOはRESETを2回押してArduino版bossacで書き込む。現在の`1-1.2`や`/media/user/RPI-RP2`は固定値として使わない。既存マウントへ重ねてmountしない。

```sh
lsusb -t
lsusb -d 2e8a:0003
lsblk -o NAME,LABEL,MOUNTPOINTS
findmnt -nro SOURCE,TARGET /media/user/RPI-RP2
udevadm info --query=path --name /dev/sda1  # lsblkで確認した実デバイスに置換
sha256sum build/t1-pico.uf2
cp -- build/t1-pico.uf2 /media/user/RPI-RP2/  # 検証済みのmountpointに置換
```

UNO R4 WiFiはRESETを2回押し、`lsusb -d 2341:1002`と`/dev/serial/by-id/`からbootloaderのシリアルポートを確認する。`bossac`の正しいArduino版、実行権限、対象ポートを確認した上で、各試験のflash scriptまたは`bossac --port="$port" -U -i`によるprobe後の書き込みを使う。通常CDCのUSB IDはRP2で`2e8a:000a`、UNOで`2341:1002`。UNOのbootloaderも同じIDを使い得るため、ttyと実際の通信も確認する。現在のPiで`bossac`コマンドは確認できていない。M5Stamp S3AはS2 READMEとESP32書き込み手順に従い、現在は対象ボード未接続で実行手順未確認。

書き込み後は、USB検出、tty生成、権限、実際のCDC通信を別々に確認する。`lsusb`だけで試験準備完了と判断しない。シリアルモニタを閉じる。USBノードの権限が不足すれば設定を変更せず、その試験用に許された権限で実行するか中断する。

```sh
udevadm settle --timeout=15
lsusb -t
ls -l /dev/serial/by-id/ /dev/ttyACM* 2>/dev/null
stat -c '%a %U:%G %n' /dev/ttyACM0  # 実際のttyに置換
id -nG
udevadm info --query=path --name=/dev/ttyACM0
```

Pi 3の内蔵USBハブでは電源操作がホストのネットワークへ波及し得る。対象ポート・独立VBUS・他機器への影響を検証していない場合は`uhubctl`を実行しない。USB bus reset、デバイス側Detach/Attach、BOOTSEL、物理VBUS遮断は別操作として記録する。

## 6. 単発、反復、中断、結果保存

個別手順の単発を先に実行し、対象と判定を確認してから反復回数を指定する。T0～T11/T12/T13/T16は`-count`、T14は1～100、T15は正の`--count`、S1/S2はホストが単発なので**毎回のfirmware再起動**と個別実行が必要。連続実行できる試験と1試行で待機する試験を混同しない。異常時は自動再試行・自動フラッシュを行わず、CSV、ログ、USB ID、ポート、時刻、LEDを保存する。Ctrl+C/SIGTERM後も未完了をPASSに数えない。

新しい結果ディレクトリを用意し、既存のCSV名を再利用しない。Linux Bashでは`set -o pipefail`を設定して`tee`でconsoleを保存し、実行直後の終了コードを記録する。各試験のCSV列と集計分母はREADMEで確認し、判定項目が未観測ならPASSに置き換えない。

```sh
cd /home/user/cdctest
run="t1/results/manual-$(date +%Y%m%d-%H%M%S)"
mkdir -p "$run"
set -o pipefail
./build/t1-pc -port /dev/ttyACM0 -count 1 -csv "$run/results.csv" 2>&1 | tee "$run/console.log"
status=${PIPESTATUS[0]}
printf '%s\n' "$status" > "$run/exit-status.txt"
sha256sum build/t1-pico.uf2 build/t1-pc "$run/results.csv" "$run/console.log" > "$run/SHA256SUMS"
```

`-csv`を持たない試験では個別の`-out`/`--out`を使う。S1/S2はホスト出力を試行別のログへ保存し、日時・サイズ・終了コード・PASS/FAILなどを一覧CSVに別途記録する。T16ではmanifest・UF2のSHA-256と実機BuildIDを照合する。集計時は「要求回数」「完了回数」「PASS/FAIL/TIMEOUT/ERROR/ABORTED/NOT_TESTED/SKIPPED」を試験の定義に応じて分け、未実施を完了数へ加えない。

## 7. マイコン別一括実行（Pi）

[`run-rp2040.sh`](run-rp2040.sh)、[`run-rp2350.sh`](run-rp2350.sh)、[`run-ra4m1.sh`](run-ra4m1.sh)は[`run-mcu-common.sh`](run-mcu-common.sh)を共有する。**実行すると対象ボードへ書き込む**。今回の実装検証ではdry-runだけを実行し、書き込み・試験は未実施。先に個別手順の配線、権限、単発確認を済ませる。一括実行はT0～T16、S1、S2を番号順、各試験でtasks→coresの順に扱う。T15のRP2向け4組は登録しない。構成数はRP2040=36、RP2350=36、RA4M1=19。指定回数の既定は各構成5回。T5のraw/serialized、T14の4モード、RP2 coresのT16通常/競合、S1の2サイズ、S2の3条件を別の実行単位として記録する。S1/S2は各条件を5回、**毎回再書き込み**する。T14はモード間も再書き込みする。

Windows PowerShellからこの4つの`.sh`と`scripts/batch-data.py`、T15の`pc/run.py`をPiの`/home/user/cdctest/`へ転送する。事前に全91組のUF2/BINと`results.json`を同じ成果物ディレクトリへ転送する。T16だけは通常の全91組ビルドのUF2/BINを使用できない。[T16専用ビルド手順](t16/TEST-PROCEDURE.md)で**各対象のBuildID入りfirmwareと同名JSON manifest**を作り、成果物ディレクトリ直下の`t16/`へ転送する。実行前にmanifestの対象、scheduler、firmware SHA-256、T16 BuildID、ホストバイナリのハッシュを照合する。T16専用manifestが不足すれば書き込み前に停止する。

転送例（Windows PowerShell）。T16の5組の成果物が揃っていることを確認してからPiへ送る。転送後にPi側の`sha256sum`でも原本と一致することを確認する。

```powershell
cd C:\Users\user\work\tinygo-usb-test
ssh user@192.168.0.52 'mkdir -p /home/user/cdctest/scripts /home/user/cdctest/t15/pc /home/user/cdctest/build/all91-20261226-192930/t16'
scp .\run-rp2040.sh .\run-rp2350.sh .\run-ra4m1.sh .\run-mcu-common.sh user@192.168.0.52:/home/user/cdctest/
scp .\scripts\batch-data.py user@192.168.0.52:/home/user/cdctest/scripts/
scp .\t15\pc\run.py user@192.168.0.52:/home/user/cdctest/t15/pc/
scp .\build\all91-20261226-192930\results.json .\build\all91-20261226-192930\*.uf2 .\build\all91-20261226-192930\*.bin user@192.168.0.52:/home/user/cdctest/build/all91-20261226-192930/
scp .\build\t16-manual\t16-*.json .\build\t16-manual\t16-*.uf2 .\build\t16-manual\t16-*.bin user@192.168.0.52:/home/user/cdctest/build/all91-20261226-192930/t16/
```

Piで既存の個別手順どおりLinux用ホストをビルドし、`--hosts`に指定する一つのディレクトリへ`t0-pc`～`t14-pc`、`t16-pc`、`s1-host`、`s2-host`として配置する。T15はPythonなので別バイナリは不要。実行スクリプトはビルドしない。出力済みホストを転送する場合もPi/aarch64用であることと実行権限を確認する。`--artifacts`内の`results.json`は、同じディレクトリの`<試験>-<target>-<scheduler>.uf2/.bin`のSHA-256と照合される。

ホストの事前ビルド例（PiのBash）。各試験のソースと`go.mod`は個別手順に従って事前転送する。これらは**一括実行時には再ビルドしない**。

```sh
cd /home/user/cdctest
mkdir -p build/batch-hosts
for n in {0..11}; do /usr/local/go/bin/go build -o "build/batch-hosts/t$n-pc" "./t$n/pc" || exit 1; done
/usr/local/go/bin/go -C t12/pc build -o ../../build/batch-hosts/t12-pc .
/usr/local/go/bin/go -C t13 build -o ../build/batch-hosts/t13-pc ./pc
/usr/local/go/bin/go -C t14 build -o ../build/batch-hosts/t14-pc ./pc
/usr/local/go/bin/go -C t16 build -o ../build/batch-hosts/t16-pc ./pc
/usr/local/go/bin/go -C s1/host build -o ../../build/batch-hosts/s1-host .
/usr/local/go/bin/go -C s2/host build -o ../../build/batch-hosts/s2-host .
(cd build/batch-hosts && sha256sum *-pc s1-host s2-host > SHA256SUMS)
```

まずPiのBashで実行順序だけを見る。この段階はポート・成果物・機材に触れない。

```sh
cd /home/user/cdctest
bash run-rp2040.sh --dry-run
bash run-rp2350.sh --dry-run
bash run-ra4m1.sh --dry-run
```

実行例。`1-1.2`は**USB物理ポート**でありttyではない。`--mount`は選択ボードの実BOOTSEL mountpoint、`--boot-port`はUNOの実bootloader ttyに置換する。`--revision`にはT15 firmwareをビルドしたTinyGo revisionを指定する。`--sudo-libusb`はlibusb対象ノードに通常ユーザーの読み書き権限がなく、`sudo -n`が事前に許可されている場合だけ指定する。権限設定は変更しない。

```sh
cd /home/user/cdctest
ART=/home/user/cdctest/build/all91-20261226-192930
HOST=/home/user/cdctest/build/batch-hosts
bash run-rp2040.sh --count 5 --port 1-1.2 --artifacts "$ART" --hosts "$HOST" --mount /media/user/RPI-RP2
# ボード交換後、接続・配線と実mountpointを再確認する
bash run-rp2350.sh --count 5 --port 1-1.2 --artifacts "$ART" --hosts "$HOST" --mount /media/user/RP2350
# UNOへの交換後、Arduino版bossacとbootloader ttyを確認する
bash run-ra4m1.sh --count 5 --port 1-1.2 --artifacts "$ART" --hosts "$HOST" --bossac /path/to/verified/bossac --boot-port /dev/ttyACM0 --revision ACTUAL_TINYGO_REVISION
```

スクリプトはBOOTSEL/UNO bootloaderへの**手動移行を表示し、`READY`の入力を待つ**。同じ物理ポート、RP2のBOOTSEL IDとvolumeの所属、UNOのbootloader ttyと`bossac -i`、firmwareのハッシュを検査してから書き込む。`udevadm settle`後、同じポートのruntime IDを最大20秒待つ。CDC試験はそのポートのttyと読み書き権限を再発見する。T13～T16はlibusbノードの権限を検査する。T11は対象だけのVBUS遮断・実測を確認済みの外付けハブと[receipt](t11/TEST-PROCEDURE.md)を`--power-config FILE`で渡した場合だけ実行し、機材・receiptが不足すれば理由付きSKIPとする。T0はホストの`SENT`をPASSとみなさず、全LEDシーケンスを人間が確認して`PASS`、`FAIL`、`NOT_TESTED`を入力する。未観測ならNOT_TESTEDで停止する。

各実行は既定で`results/batch/<mcu>-<日時>-<乱数>/`に`config.txt`、ハッシュ一覧、`units.csv`、個別の`console.log`・flash/列挙ログ、`summary.txt`を新規保存する。`--results DIR`で親ディレクトリを変更できる。`units.csv`には対象、scheduler、試験/モード、SHA-256、実行コマンド、試行数、結果、開始/終了/経過時間を記録する。集計は**実行単位**の件数で、各試験内部の5回・T13の7ケース等の内訳は各ホストのCSVで読む。FAIL/ERROR/TIMEOUT/ABORTEDでは停止し、異常試行を自動再試行しない。T16競合だけは既存ホストが正常復旧を確認したNOT_TESTEDを記録して次へ進む。それ以外のNOT_TESTEDは停止する。

中断した構成から再開するときは、画面に表示された実行ディレクトリを指定する。設定と全firmware/hostのSHA-256が前回と一致しなければ再開を拒否する。完了したPASS/SKIPとT16競合のNOT_TESTEDは再実行しない。異常・未完了の実行単位は、新しいログ/CSVを作って**同じ構成から**実行する。原因を確認してから手動で再開する。

```sh
cd /home/user/cdctest
bash run-rp2040.sh --count 5 --port 1-1.2 --artifacts "$ART" --hosts "$HOST" --mount /media/user/RPI-RP2 --resume /home/user/cdctest/results/batch/rp2040-RUN_ID
```

5回ずつの**計画見積もり**はRP2040とRP2350が各40～90分、RA4M1が20～50分。RP2はT11も実行する場合に約91回、T11をSKIPする場合は約89回、RA4M1はそれぞれ約46回/45回の書き込みを含む。1回の手動bootloader移行・書き込み・再列挙を20～45秒、ホストの各試行を個別手順の待機時間と通常のUSB応答から数秒～数十秒と仮定した概算で、**実測ではない**。手動待機、権限問題、T11の設備準備、異常調査は上限に含めない。

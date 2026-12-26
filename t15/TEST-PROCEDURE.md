# T15 実行手順

目的：UNO R4 WiFiでUSB構成選択中のpipe解放失敗を一度注入し、EP0 STALL、構成0、再試行とBus Reset後のCDC復旧をF1～F10で確認する。[README.md](README.md)と[共通手順](../TEST-PROCEDURE.md)を参照する。

## 事前条件と機材

UNO R4 WiFi (RA4M1) 1台、USBデータケーブル、`arduino-uno-r4-wifi`対応TinyGo、PiのPython 3/PyUSB/libusb/`lsusb`、Arduino版bossac。schedulerはtasksだけ。T15のRP2040/Pico 2向け4構成はRA4M1固有のpipe開放失敗注入という試験目的に適合せず、91構成の対象外。現在UNOは未接続で、Piの`bossac`コマンドは未確認。TinyGo内部symbolに依存するので、コンパイルできる対応revisionを選んで記録する。runtimeは`cafe:5a15`。ボード内蔵LEDは心拍でありUSB転送の判定に使わない。

## 1. WindowsでビルドしPiへ転送

Windows PowerShellで実行。`build`の出力先は実在する新規ディレクトリにする。WindowsのTinyGo開発版と対応ソースツリーが一致することを確認し、次を実行する。

```powershell
cd C:\Users\user\work\tinygo-usb-test
$env:TINYGOROOT = (Resolve-Path ..\tinygo).Path
& ..\tinygo\build\tinygo.exe version
New-Item -ItemType Directory -Force .\build\t15-manual | Out-Null
& ..\tinygo\build\tinygo.exe build -target=arduino-uno-r4-wifi -serial=usb -scheduler=tasks -o .\build\t15-manual\t15.bin .\t15\firmware
Get-FileHash .\build\t15-manual\t15.bin -Algorithm SHA256
ssh user@192.168.0.52 'mkdir -p /home/user/cdctest/t15/pc /home/user/cdctest/build/t15-manual'
scp .\build\t15-manual\t15.bin user@192.168.0.52:/home/user/cdctest/build/t15-manual/
scp .\t15\pc\run.py user@192.168.0.52:/home/user/cdctest/t15/pc/
```

現在のWindows TinyGo開発版でT15がコンパイルできるかは未確認。成功した場合もPiの`sha256sum /home/user/cdctest/build/t15-manual/t15.bin`と照合する。Pi上で`python3 -m pip show pyusb`、libusb、対象への権限を確認する。PythonホストなのでGo host buildは不要。

## 2. 書き込みと単発

対象UNOのRESETを2回押し、Piで`lsusb -d 2341:1002`、`/dev/serial/by-id/`、`udevadm info`からbootloader portを確認する。bossacのArduino版とポートへのアクセスを検証し、対象が明確な場合だけPiのBashで実行する。

```sh
ssh user@192.168.0.52
cd /home/user/cdctest
port=/dev/ttyACM0                 # bootloaderの実ポートに置換
bossac=/path/to/verified/bossac  # Arduino UNO R4 WiFi対応版
firmware=/home/user/cdctest/build/t15-manual/t15.bin
timeout 10s "$bossac" --port="$port" -U -i
timeout 60s "$bossac" --port="$port" -U -e -w "$firmware" -R
udevadm settle --timeout=15
lsusb -d cafe:5a15
```

`cafe:5a15`の同じ物理ポートへの再列挙とUSBノード権限を確認する。以下はPiのBashで試験ディレクトリから実行する。`revision`は実際にビルドしたTinyGo版に置換する。複数のT15があれば`--bus`と`--ports`の両方で対象を明示する。

```sh
cd /home/user/cdctest/t15
revision=YOUR_TINYGO_REVISION
python3 pc/run.py --revision "$revision" --count 1 --out ./results/manual-single
```

## 3. 反復・初期化・判定

単発F1～F10とCSVを確認してから`python3 pc/run.py --revision "$revision" --count 100 --out ./results/manual-repeat`を実行する。異なる出力ディレクトリを使う。ホストが各試行内で注入・再試行・Bus Resetと再列挙を行うため、正常時の試行間手動flashは不要。通信前提や対象同定に失敗したら停止し、自動再試行しない。

正常出力例は`[1/1] PASS <elapsed>`、F1～F10が各PASS、最後に`RESULT PASS`。有効な不一致・操作失敗はFAIL、期限超過はTIMEOUT、中断はABORTED、到達しないF項目はSKIPでありPASSに数えない。F3～F5だけの不一致ではrunnerが後続観測を続ける仕様を変更しない。内部sentinel値と実際のUSB interface/haltを混同しない。

## 4. 保存先

`t15/results/manual-single`と`manual-repeat`の時刻付きCSV、consoleログ、firmware SHA-256、TinyGo版、bossac版、bootloader/runtime USB IDと物理ポートを保存する。試験結果は新しいディレクトリを使用し、以前のCSVを上書きしない。

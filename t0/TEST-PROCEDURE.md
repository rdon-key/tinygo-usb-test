# T0 実行手順

目的：CDC制御のLED順次点灯とGP28心拍。試験仕様とLEDの詳細は[README.md](README.md)、共通の転送・識別・保存方法は[共通手順](../TEST-PROCEDURE.md)を参照する。

## 対象・配線・事前条件

Pico (RP2040)とPico 2 (RP2350)は`tasks`/`cores`、UNO R4 WiFi (RA4M1)は`tasks`に対応する。USBデータケーブルでPiへ接続し、同時に対象ボードを1台だけ選ぶ。RP2の外部status LEDはGP14/15/26/27、心拍はGP28。UNOの外部status LEDはD2/D3/D4/D5、心拍は内蔵D13。LEDの極性と電流制限抵抗を現物で確認する。`LED 14`等は論理名であり、UNOでは順にD2等へ対応する。心拍だけでUSB正常とは判断しない。RA4M1での`cores`は対象外。ビルド成功だけでUSB動作を保証しない。

## 1. WindowsでfirmwareをビルドしPiへ転送

Windows PowerShellで実行する。使用するtargetとschedulerの組を1つ選び、出力名を分離する。TinyGo開発版は[共通手順](../TEST-PROCEDURE.md)で版とハッシュを記録したものを使う。RA4M1には`-serial=usb`が必要。最適化は既定値。rootの`go.mod`と共通のボード/USB ID処理も試験ソースの一部である。

```powershell
cd C:\Users\user\work\tinygo-usb-test
$target = 'pico'              # pico / pico2 / arduino-uno-r4-wifi
$scheduler = 'tasks'         # RP2: tasks/cores、UNO: tasks
$ext = if ($target -eq 'arduino-uno-r4-wifi') { 'bin' } else { 'uf2' }
$artifact = ".\build\t0-manual\t0-${target}-${scheduler}.${ext}"
New-Item -ItemType Directory -Force .\build\t0-manual | Out-Null
$buildFlags = @('build', "-target=$target", "-scheduler=$scheduler")
if ($target -eq 'arduino-uno-r4-wifi') { $buildFlags += '-serial=usb' }
$buildFlags += @('-o', $artifact, '.\t0\firmware\main.go')
& ..\tinygo\build\tinygo.exe @buildFlags
if ($LASTEXITCODE -ne 0) { throw 'firmware build failed' }
Get-FileHash $artifact -Algorithm SHA256
ssh user@192.168.0.52 'mkdir -p /home/user/cdctest/internal/hostusb /home/user/cdctest/t0/pc /home/user/cdctest/build/t0-manual'
scp .\go.mod user@192.168.0.52:/home/user/cdctest/
scp .\internal\hostusb\*.go user@192.168.0.52:/home/user/cdctest/internal/hostusb/
scp .\t0\pc\*.go user@192.168.0.52:/home/user/cdctest/t0/pc/
scp $artifact user@192.168.0.52:/home/user/cdctest/build/t0-manual/
```

PiのBashでホストをビルドする。Windows用ホストバイナリはPiで使わない。`go.mod`とホストのソースはfirmwareと同じ取得時点のものを転送する。

```sh
ssh user@192.168.0.52
cd /home/user/cdctest
/usr/local/go/bin/go build -o build/t0-pc ./t0/pc
sha256sum build/t0-pc build/t0-manual/*
```

## 書き込み・再列挙

Piで選んだボードの物理ポートを特定する。[共通手順](../TEST-PROCEDURE.md#5-mcu識別書き込み再列挙)のBOOTSEL/bootloader識別、mountpoint、ハッシュ照合、権限確認を省略しない。Pico/Pico 2は確認済みBOOTSEL volumeへ対象UF2をコピーする。UNOはRESETを2回押し、Arduino版`bossac`と実bootloader ttyを確認した後に対象BINを書き込む。**次の2経路のうち対象の1つだけ**を実行する。

```sh
cd /home/user/cdctest
target=pico; scheduler=tasks                    # Windowsビルドと一致させる
mountpoint=/media/user/RPI-RP2                 # 対象の実mountpointへ置換
sha256sum "build/t0-manual/t0-$target-$scheduler.uf2"
cp -- "build/t0-manual/t0-$target-$scheduler.uf2" "$mountpoint/"
```

```sh
cd /home/user/cdctest
bootport=/dev/ttyACM0                           # UNO bootloaderの実ポート
bossac=/path/to/verified/arduino-bossac         # 実行可能なArduino版
firmware="build/t0-manual/t0-arduino-uno-r4-wifi-tasks.bin"
timeout 10s "$bossac" --port="$bootport" -U -i
timeout 60s "$bossac" --port="$bootport" -U -e -w "$firmware" -R
```

書き込み後のPiで`udevadm settle --timeout=15`、同じ物理ポートのUSB再列挙、CDC ttyの生成と実行ユーザーの読み書き権限を確認する。RP2の通常CDC IDは`2e8a:000a`、UNOの既定IDは`2341:1002`。UNOのbootloaderも同じIDを使い得るため、IDだけでfirmware起動を確定しない。シリアルモニタを閉じ、実際のttyを設定する。Pico 2やUNOの結果をRP2040と取り違えないようtarget/scheduler/firmware SHA-256をCSVと共に記録する。

```sh
cd /home/user/cdctest
udevadm settle --timeout=15
lsusb -t
ls -l /dev/serial/by-id/ /dev/ttyACM* 2>/dev/null
id -nG
PORT=/dev/ttyACM0                              # 確認したCDC ttyへ置換
stat -c '%a %U:%G %n' "$PORT"
```

## 2. 単発・反復

PiのBashで実行する。CSVは試験の`t0/results/`以下に新規作成する。T0には`-csv`引数がない。保存先を明示する場合は`CDCTEST_CSV`環境変数へ未使用のパスを設定し、consoleは`tee`で別ファイルに保存する。反復前に単発の判定とUSB IDを確認する。

```sh
./build/t0-pc -port "$PORT" -count 1 -hold 1s
./build/t0-pc -port "$PORT" -count 10 -hold 1s
```


ホストはLEDの状態を読まない。`SENT`だけでは試験PASSとは言えないため、各回の目視記録を別途残す。

## 3. 判定、試行間の状態、異常時

`SENT`は送信完了だけを示す。GP14→GP15→GP26→GP27が一つずつ点灯し最後に消灯することを目視確認する。書込み失敗はFAIL、2秒の期限超過はTIMEOUT、中断はABORTED。 `-count 0`は無期限実行でありCtrl+Cまで続く。通常のFAIL・TIMEOUT・ABORTEDを区別し、試験コードの結果分類と制限時間を変更しない。

各回の開始前にLEDの消灯状態と対象のCDCポートを確認する。異常ならホストが試みるALL OFFの結果も保存し、原因不明のまま次を開始しない。 正常な反復では同じfirmwareを使う。失敗時は追加操作・自動リセット・無条件の再試行をせず、ポート、USB ID、LED、console、CSV、ファームウェアSHA-256を保存する。ホスト全体の停止やPi内蔵ハブの電源操作はしない。

## 4. 保存先と出力の読み方

`t0/results/t0-<timestamp>.csv`と別途保存したconsoleログ、目視記録を保存する。正常な送信出力の例は`[0001] SENT elapsed=<elapsed>`で、最後に集計・CSVパスが表示される。T0の目視判定は別記録とする。CSVに未計測値があれば測定不一致と混同しない。試験の詳細な正常例と例外は[README.md](README.md)を参照する。

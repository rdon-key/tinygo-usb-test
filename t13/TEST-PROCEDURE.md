# T13 実行手順

目的：Bulk OUTの0 B転送を含む7種類の入力に対し、受信callbackの回数と長さの順序を調べる。仕様は[README.md](README.md)、共通操作は[共通手順](../TEST-PROCEDURE.md)。

## 事前条件・機材

Pico (RP2040)とPico 2 (RP2350)はtasks/cores、UNO R4 WiFi (RA4M1)はtasks。PiのGo、Cコンパイラ、`pkg-config`、libusb開発ファイル、`cafe:5a13`へのアクセスが必要。Picoは`-serial=none`、RA4M1は`-serial=usb`で、後者にはRA4M1 USB対応のTinyGo開発版とArduino版bossacが必要。今のPiはPicoが接続中で、Pico 2/UNOとbossacコマンドは未確認。Pico GP28/UNOの内蔵LEDは心拍であり、callback成功の証拠ではない。

## 1. Windowsでの転送またはPiでのビルド

Windows PowerShell：`cd C:\Users\user\work\tinygo-usb-test`。`t13/go.mod`、`firmware/`、`pc/`、`internal/`、`setup-pi.sh`、対象の`flash-test-*.sh`をPiの`/home/user/cdctest/t13/`に転送する。Windows開発版を使う場合は[build-transfer.ps1](build-transfer.ps1)を対象とPi接続情報を確認して使い、生成bundleとSHA256SUMSを転送する。以下はPiのBashでPicoをビルドする例。RA4M1は確認済みの開発版TinyGoで`-target=arduino-uno-r4-wifi -serial=usb -scheduler=tasks -o t13-ra4m1.bin ./firmware`を`t13/`から実行する。

```sh
ssh user@192.168.0.52
cd /home/user/cdctest/t13
/usr/local/bin/tinygo version
/usr/local/bin/tinygo build -target=pico -serial=none -scheduler=tasks -o t13-pico.uf2 ./firmware
sha256sum t13-pico.uf2 > SHA256SUMS
bash setup-pi.sh --build-only
sha256sum t13-pc
```

`setup-pi.sh`はホストをビルドし単体試験も実行する。`SHA256SUMS`を保存し、Windowsから転送した場合は両側のSHA-256を照合する。

### RP2のcores・Pico 2のビルドと書き込み

上のPi例はPico/tasks用。RP2の他構成はWindows PowerShellで次を実行し、UF2をPiに転送する。Pico 2は`flash-test-pi.sh`のPico専用BOOTSEL判定を使わず、共通手順でRP2350 volumeと物理ポートを確認しUF2を手動コピーする。ホストは上でビルドした`./t13-pc -count 1 -out results`を同じ条件で使う。

```powershell
cd C:\Users\user\work\tinygo-usb-test
$target='pico2'                 # pico / pico2
$scheduler='cores'             # tasks / cores
New-Item -ItemType Directory -Force .\build | Out-Null
$artifact="$(Get-Location)\build\t13-${target}-${scheduler}.uf2"
Push-Location .\t13
try { & ..\..\tinygo\build\tinygo.exe build "-target=$target" "-scheduler=$scheduler" -serial=none -o $artifact ./firmware; if($LASTEXITCODE -ne 0){throw 'build failed'} } finally { Pop-Location }
Get-FileHash $artifact -Algorithm SHA256
ssh user@192.168.0.52 'mkdir -p /home/user/cdctest/build'
scp $artifact user@192.168.0.52:/home/user/cdctest/build/
```

PiのBash：`cd /home/user/cdctest`から実行する。`MOUNT`は確認済みのPico/Pico 2のBOOTSEL volumeとする。UNOは従来の`flash-test-ra4m1.sh`を使用する。

```sh
MOUNT=/path/to/verified/boot-volume
sha256sum build/t13-pico2-cores.uf2
cp -- build/t13-pico2-cores.uf2 "$MOUNT/"
udevadm settle --timeout=15
cd /home/user/cdctest/t13
./t13-pc -count 1 -out results
```

## 2. 書き込みと単発

PicoのみをBOOTSELへ入れ、物理ポートと`RPI-RP2`のmountpointを[共通手順](../TEST-PROCEDURE.md#5-mcu識別書き込み再列挙)で確認する。次はPiのBash、`/home/user/cdctest/t13`から実行する。scriptはUF2を書き込み、`cafe:5a13`の再列挙後に単発を実行する。

```sh
cd /home/user/cdctest/t13
lsblk -o NAME,LABEL,MOUNTPOINTS
bash flash-test-pi.sh --mount /media/user/RPI-RP2 --count 1  # 確認済みmountpointに置換
```

UNOではRESETを2回押し、`lsusb -d 2341:1002`と`/dev/serial/by-id/`でbootloaderを特定し、Arduino `bossac 1.9.1-arduino7`の実パスを確認する。`bash flash-test-ra4m1.sh --flash --port "$PORT" --bossac "$BOSSAC" --count 1`を使う。現在このボードとbossacは未確認なので、確認前には実行しない。

## 3. 反復・初期化・判定

単発のVID:PID、結果、CSVを確認してから、同じfirmwareでPiの`t13/`から`bash flash-test-pi.sh --test-only --count 100`、UNOは`./t13-pc -count 100 -out results`を実行する。UNOのflash scriptは`--check`と`--flash`専用で、反復のみの引数はない。1 sweepが7ケースで、正常時は各転送長とEP0 callbackログが表の期待値に一致し、全試行PASS。各ケースの結果は独立記録し、異常後の自動再試行をしない。正常な反復では再書き込み不要。USB転送短縮・callback不一致はFAIL、期限超過はTIMEOUT、他のlibusb異常はERROR、中断はABORTED。firmwareの心拍は合否に含めない。

## 4. 保存

`t13/results/`の新規CSV、consoleログ、`SHA256SUMS`、使用したTinyGo版、hostハッシュ、物理ポートと対象ボードを保存する。正常出力例は7ケースのPASSとsweepのPASS集計。CSVの試行数はsweep数と7ケースの記録数を区別して読む。旧結果は上書きしない。

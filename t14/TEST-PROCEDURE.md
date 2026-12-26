# T14 実行手順

目的：USB構成の再適用、0→1の構成循環、Bus Reset後にBulk OUT `0x04`→Interrupt IN `0x85`の16 Bエコーを検証する。[README.md](README.md)、[REPRODUCE.md](REPRODUCE.md)、[共通手順](../TEST-PROCEDURE.md)を参照する。

## 事前条件・機材

Pico (RP2040)とPico 2 (RP2350)はtasks/cores、UNO R4 WiFi (RA4M1)はtasks。うち1台を接続する。PiのGo 1.22以上、Cコンパイラ、`pkg-config`、libusb開発ファイル、`lsusb`、対象`cafe:5a14`へのアクセスが必要。Pico/Pico 2はTinyGo 0.44.0、UNOはRA4M1 USB対応の開発版TinyGoとArduino版bossacが必要。現在の接続はPicoだけで、Pico 2/UNOの書き込み経路は未確認。

## 1. ビルドとPiへの転送

Windows PowerShellで`cd C:\Users\user\work\tinygo-usb-test`。選んだ対象のTinyGoでfirmwareをビルドし、`t14/go.mod`、`firmware/`、`pc/`、`internal/`、`setup-pi.sh`、対象`flash-test-*.sh`と一緒に新しいPi bundleへ転送する。[build-transfer.ps1](build-transfer.ps1)はTinyGoのソース・バイナリを確認し3対象をビルドするため、全対象の依存が揃わない場合は[REPRODUCE.md](REPRODUCE.md)の1対象ずつの手順を使う。PiのPico向け例：

```sh
ssh user@192.168.0.52
cd /home/user/cdctest/t14
mkdir -p build
/usr/local/bin/tinygo build -target=pico -serial=usb -scheduler=tasks -o build/t14-pico.uf2 ./firmware
sha256sum build/t14-pico.uf2 > build/SHA256SUMS
bundle=/home/user/cdctest/build/t14-manual
mkdir -p "$bundle"
cp go.mod setup-pi.sh flash-test-*.sh "$bundle/"
cp -r pc internal "$bundle/"
cp build/t14-pico.uf2 "$bundle/"
(cd "$bundle" && sha256sum t14-pico.uf2 > SHA256SUMS)
```

Pi上の新規bundleで次を実行する。別の対象を使う場合は、対象のfirmware名で`SHA256SUMS`を作る。[REPRODUCE.md](REPRODUCE.md)のbundle構成も確認する。

```sh
cd /home/user/cdctest/build/t14-manual
sha256sum -c SHA256SUMS
bash setup-pi.sh --build-only
```

Pico 2は`-target=pico2`と`RP2350`ボリューム、UNOは`-target=arduino-uno-r4-wifi`と`.bin`を使う。WindowsとPiでfirmware SHA-256を照合する。現在のPiでUNO向け`bossac`コマンドは未確認。

### RP2のcores構成

上のbundle/flash例はtasks。RP2040/Pico 2 coresはWindows PowerShellで次を実行して対象UF2をPiへ転送し、共通手順でBOOTSELと物理ポートを確認して手動コピーする。`setup-pi.sh --build-only`で作った同じホスト`./t14-pc`を使用し、後続の4モード・判定条件を変更しない。

```powershell
cd C:\Users\user\work\tinygo-usb-test
$target='pico2'                 # pico / pico2
New-Item -ItemType Directory -Force .\build | Out-Null
$artifact="$(Get-Location)\build\t14-${target}-cores.uf2"
Push-Location .\t14
try { & ..\..\tinygo\build\tinygo.exe build "-target=$target" -scheduler=cores -serial=usb -o $artifact ./firmware; if($LASTEXITCODE -ne 0){throw 'build failed'} } finally { Pop-Location }
Get-FileHash $artifact -Algorithm SHA256
ssh user@192.168.0.52 'mkdir -p /home/user/cdctest/build'
scp $artifact user@192.168.0.52:/home/user/cdctest/build/
```

PiのBash：`cd /home/user/cdctest`で`MOUNT`を確認した対象volumeへ置換して実行する。

```sh
MOUNT=/path/to/verified/boot-volume
sha256sum build/t14-pico2-cores.uf2
cp -- build/t14-pico2-cores.uf2 "$MOUNT/"
udevadm settle --timeout=15
```

## 2. 書き込みと単発

対象を1台だけ接続し、Pico系はBOOTSELのUSB ID、`INFO_UF2.TXT`、実mountpointを確認する。UNOはRESETを2回押し、bootloaderのUSB ID/シリアルとbossac実行ファイルを確認する。Piのbundleから対象に合う1つのscriptを使用する。flash scriptが書込み後にbaselineを1回実行するので、その結果とCSVを保存する。

```sh
cd /home/user/cdctest/build/t14-manual
bash flash-test-pico.sh --mount /media/user/RPI-RP2 -mode baseline -count 1  # 確認済みmountpointへ置換
# Pico 2: bash flash-test-pico2.sh --mount /path/to/RP2350 -mode baseline -count 1
# UNO: bash flash-test-ra4m1.sh --flash "$PORT" "$BOSSAC" -mode baseline -count 1
```

## 3. 4モードと反復

各モードの前に**同じボードを再起動し新しいUSBアドレスを確認**する。直接ホストをPiのbundleから実行する。単発でbaseline、same、cycle、resetを別CSVに保存してから、選ぶモードを`-count 100`まで反復する。新しい実行では`-out`に未使用のディレクトリを指定する。例の再起動手段はボードごとに確認する。

```sh
cd /home/user/cdctest/build/t14-manual
lsusb -d cafe:5a14
./t14-pc -mode baseline -count 1 -out results/baseline-single
./t14-pc -mode same     -count 1 -out results/same-single
./t14-pc -mode cycle    -count 1 -out results/cycle-single
./t14-pc -mode reset    -count 1 -out results/reset-single
./t14-pc -mode same     -count 100 -out results/same-repeat
```

上の4つの単発コマンドを連続で打つだけでは再起動条件を満たさない。**各行の前に**ボードを再起動し、物理ポート、`cafe:5a14`、新しいアドレスを確認する。反復試行内の構成遷移はホストが行う。異常時の自動再試行はしない。

## 4. 判定と保存

正常出力は選んだmodeとVID:PID、構成1の読み出し、2つの16 Bエコー一致、`PASS`とCSVパス。操作失敗・不一致はFAIL、期限切れはTIMEOUT、中断はABORTED。結果はbundleの`results/`のモード別CSV、consoleログ、firmware/host SHA256SUMS、TinyGo版、対象と物理ポートを保存する。baselineの事前エコーは遷移モードの反復件数に含めない。

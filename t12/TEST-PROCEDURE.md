# T12 実行手順

目的：デバイスがCDC受信を一時停止した後の受信長とSHA-256を検証する。v2の[README.md](README.md)と[共通手順](../TEST-PROCEDURE.md)を併読する。

## 事前条件と機材

Pico (RP2040)とPico 2 (RP2350)はtasks/cores、UNO R4 WiFi (RA4M1)はtasks。RP2はGP14/15/26/27/28、UNOは外部D2/D3/D4/D5と内蔵D13を使う。USBデータケーブルと外部LED・抵抗を用意する。元の比較条件はTinyGo 0.43.0で作った元のv2 firmwareとv2 hostを組み合わせる。現在Piで確認したTinyGoは0.44.0なので、元の条件を再現するには0.43.0を別途用意して`TINYGO`へ指定する。別版での結果は版を明記し、元の比較に混ぜない。LED極性を現物で確認する。

## 1. Windowsから転送しPiでビルド

Windows PowerShell：`cd C:\Users\user\work\tinygo-usb-test`。`t12/firmware/`、`t12/pc/`、`t12/firmware/go.mod`, `t12/pc/go.mod`、READMEを[共通のscp手順](../TEST-PROCEDURE.md#3-raspberry-piへの接続転送)でPiの`/home/user/cdctest/t12/`に転送する。Piへ`ssh user@192.168.0.52`で接続し、以下をPiのBashで実行する。

```sh
cd /home/user/cdctest
TINYGO=/path/to/verified/tinygo  # 元のv2比較では0.43.0を指定
"$TINYGO" version
mkdir -p build
(cd t12/firmware && "$TINYGO" build -target=pico -scheduler=tasks -o ../../build/t12-pico.uf2 .)
/usr/local/go/bin/go -C t12/pc build -o ../../build/t12-pc .
sha256sum build/t12-pico.uf2 build/t12-pc
```

`TINYGO`は実在する実行ファイルの絶対パスに置換する。対象RP2をBOOTSELにし、物理ポートとmountpointを共通手順で確認してから対応UF2をコピーする。UNOはArduino版bossacの実行ファイルとbootloader ttyを確認して対応BINを書き込む。再列挙後に`udevadm settle --timeout=15`、tty、読み書き権限を確認する。

### 追加target・schedulerのビルドと書き込み

上のPiコマンドは歴史的なPico/tasks比較例。他の構成はWindows PowerShellで以下を実行し、生成したUF2/BINを共通手順でPiへ転送する。TinyGo 0.43.0を使わない結果は元のv2再現と区別する。ホストは上と同じ`/usr/local/go/bin/go -C t12/pc build -o ../../build/t12-pc .`を使う。

```powershell
cd C:\Users\user\work\tinygo-usb-test
$target='pico2'                 # pico / pico2 / arduino-uno-r4-wifi
$scheduler='tasks'             # RP2: tasks/cores、UNO: tasks
$ext=if($target -eq 'arduino-uno-r4-wifi'){'bin'}else{'uf2'}
New-Item -ItemType Directory -Force .\build | Out-Null
$artifact="$(Get-Location)\build\t12-${target}-${scheduler}.${ext}"
$opts=@('build',"-target=$target","-scheduler=$scheduler")
if($target -eq 'arduino-uno-r4-wifi'){$opts+='-serial=usb'}
$opts+=@('-o',$artifact,'.')
Push-Location .\t12\firmware
try { & ..\..\..\tinygo\build\tinygo.exe @opts; if($LASTEXITCODE -ne 0){throw 'build failed'} } finally { Pop-Location }
Get-FileHash $artifact -Algorithm SHA256
ssh user@192.168.0.52 'mkdir -p /home/user/cdctest/build'
scp $artifact user@192.168.0.52:/home/user/cdctest/build/
```

RP2は対象ボードのBOOTSEL ID、物理ポート、mountpointを確認してからUF2をコピーする。UNOはRESETを2回押し、確認済みのArduino版bossacでBINを書き込む。両経路とも[共通手順](../TEST-PROCEDURE.md#5-mcu識別書き込み再列挙)の再列挙とtty権限確認を行う。

```sh
cd /home/user/cdctest
# RP2: 確認済みBOOTSEL mountpointだけを指定
cp -- "build/t12-pico2-tasks.uf2" "/path/to/verified/RP2350/"
# UNO: 別操作として確認済みbossacとbootloader ttyを使用
timeout 60s "$BOSSAC" --port="$BOOTPORT" -U -e -w "build/t12-arduino-uno-r4-wifi-tasks.bin" -R
udevadm settle --timeout=15
```

## 2. 単発と反復

PiのBashで`cd /home/user/cdctest`から実行する。`PORT`は実機のCDC tty。出力先は未使用のディレクトリを選ぶ。1回の試行は4,096 B、休止1秒、観測3秒の例。

```sh
PORT=/dev/ttyACM0  # 現物確認したttyに置換
./build/t12-pc -port "$PORT" -size 4096 -pause 1s -observe 3s -count 1 -out /home/user/cdctest/t12/results/manual-single
./build/t12-pc -port "$PORT" -size 4096 -pause 1s -observe 3s -count 100 -out /home/user/cdctest/t12/results/manual-repeat
```

最初に単発のCSV・判定を確認してから反復する。64 B/0 msなど別条件は別出力先で独立実行する。同じfirmwareで複数試行を処理し、正常時は試行間の手動リセットを要しない。異常停止後は旧データを隠すflushや自動再試行をせず、ログとLED状態を保存する。

## 3. 判定と保存

正常時は`[1/1] PASS <elapsed>`と、送信・受信長、SHA-256一致、最終CSVパスが表示される。全バイト書込み、受信長・SHA-256一致、完了ACKがPASS。長さ/ハッシュの有効な不一致はFAIL、期限超過はTIMEOUT、無効な交換はERROR、中断はABORTED。未測定値を不一致と混同しない。CSVは`-out`に指定した`t12/results/`内に新規生成される。実行時のfirmware SHA-256、TinyGo版、consoleログも同じ実行記録に保存する。

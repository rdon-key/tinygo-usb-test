# S1 実行手順

目的：デバイスが最初の1 Bを読んでから5秒休止した際のCDC受信長とSHA-256を比較する。[README.md](README.md)と[共通手順](../TEST-PROCEDURE.md)を参照する。

## 事前条件と機材

Pico (RP2040)とPico 2 (RP2350)はtasks/cores、UNO R4 WiFi (RA4M1)はtasks。USBデータケーブルと同じ物理ポートを確認できるPiを使う。元の不具合再現にはTinyGo 0.43.0が必要。現在PiのTinyGoは0.44.0であり、元の版は未確認。比較したい版の実行ファイルを用意して版とハッシュを記録する。firmwareは1回応答後に待機し続けるため、**各試行前に対象ボードを再起動**する。GP28の共通心拍規則を持つ試験ではないため、LED状態だけを判定に使わない。

## 1. 転送、ビルド、書き込み

Windows PowerShellで`cd C:\Users\user\work\tinygo-usb-test`から`s1/firmware/`、`s1/host/`をPiの`/home/user/cdctest/s1/`へ転送する。Piで`ssh user@192.168.0.52`後、以下をBashで実行する。

```sh
cd /home/user/cdctest
TINYGO=/path/to/verified/tinygo  # 比較対象の版に置換
"$TINYGO" version
mkdir -p build
(cd s1/firmware && "$TINYGO" build -target=pico -scheduler=tasks -o ../../build/s1-pico-tasks.uf2 .)
/usr/local/go/bin/go -C s1/host build -o ../../build/s1-host .
sha256sum build/s1-pico-tasks.uf2 build/s1-host
```

PicoをBOOTSELにし、`lsusb -d 2e8a:0003`、`lsblk`、`findmnt`、`udevadm`で対象だけを確認してから`cp -- build/s1-pico-tasks.uf2 <確認済みRPI-RP2のmountpoint>/`。再列挙後に同じ物理ポート、CDC tty、実行ユーザーの読み書き権限を確認する。

### Pico 2・UNOおよびcoresのビルド

上のPiコマンドは元のPico/tasksの例。他の組合せはWindows PowerShellで次を実行し、個別名の成果物をPiへ転送する。UNOでは`-serial=usb`が必須。ホストの`./build/s1-host`は同じものを使う。

```powershell
cd C:\Users\user\work\tinygo-usb-test
$target='pico2'                 # pico / pico2 / arduino-uno-r4-wifi
$scheduler='tasks'             # RP2: tasks/cores、UNO: tasks
$ext=if($target -eq 'arduino-uno-r4-wifi'){'bin'}else{'uf2'}
New-Item -ItemType Directory -Force .\build | Out-Null
$artifact="$(Get-Location)\build\s1-${target}-${scheduler}.${ext}"
$opts=@('build',"-target=$target","-scheduler=$scheduler")
if($target -eq 'arduino-uno-r4-wifi'){$opts+='-serial=usb'}
$opts+=@('-o',$artifact,'.')
Push-Location .\s1\firmware
try { & ..\..\..\tinygo\build\tinygo.exe @opts; if($LASTEXITCODE -ne 0){throw 'build failed'} } finally { Pop-Location }
Get-FileHash $artifact -Algorithm SHA256
ssh user@192.168.0.52 'mkdir -p /home/user/cdctest/build'
scp $artifact user@192.168.0.52:/home/user/cdctest/build/
```

RP2は対象ボードのBOOTSEL ID、物理ポート、mountpointを確認してからUF2をコピーする。UNOはRESETを2回押し、確認済みのArduino版bossacでBINを書き込む。両経路とも[共通手順](../TEST-PROCEDURE.md#5-mcu識別書き込み再列挙)の再列挙とtty権限確認を行う。各試行の再起動方法はボード別に確認し、UNOでPico向け1200 baud/BOOTSELの例を使わない。

## 2. 単発と反復

PiのBashで、実際のttyを`PORT`へ入れ、次の単発を実行する。

```sh
cd /home/user/cdctest
PORT=/dev/ttyACM0  # 現物確認したttyに置換
mkdir -p s1/results/manual-single
set -o pipefail
./build/s1-host -port "$PORT" -size 1024 2>&1 | tee s1/results/manual-single/console.log
status=${PIPESTATUS[0]}
printf '%s\n' "$status" > s1/results/manual-single/exit-status.txt
```

反復では未使用の`s1/results/<run-id>/`を作り、試行番号ごとにファームウェアを**再起動**し、上の識別・権限確認とホスト実行を1回ずつ繰り返す。確認済みPicoでは1200 baudのBOOTSEL要求後に同一UF2を再書き込みした実績があるが、再起動手段とポートを毎回検証する。手順例：`stty -F "$PORT" 1200 hupcl`、BOOTSELを確認、同じUF2のハッシュ照合とコピー、再列挙後に`./build/s1-host -port "$PORT" -size 1024`。`-count`はホストに無い。各試行の開始・終了時刻、終了コード、`Result`、受信長を別名ログと一覧CSVに記録する。非PASSならそこで停止し、勝手に再実行しない。

## 3. 判定と保存

正常出力例：`Sent : 1024 B`、`Received : 1024 B`、`SHA-256 : MATCH`、`Result : PASS`。長さとSHA-256の両方が一致すればPASS、不一致はFAIL、通信エラーはERROR、期限超過はTIMEOUT。中断した全体実行はABORTEDとして完了試行数を別記する。S1ホストはCSVを作らないため、操作者が試行別ログと一覧CSVを`s1/results/<run-id>/`に保存する。firmware/hostのハッシュと版も同じ場所へ記録する。

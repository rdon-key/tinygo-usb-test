# S2 実行手順

目的：受信RingBuffer競合下での長さ・バイト一致を検証する。[README.md](README.md)と[共通手順](../TEST-PROCEDURE.md)を参照する。

## 事前条件と機材

Pico (RP2040)とPico 2 (RP2350)はtasks/cores、UNO R4 WiFi (RA4M1)はtasks。既存のM5Stamp S3A構成も維持する。USBデータケーブルを使う。標準READMEのfirmware例は`-scheduler=tasks`。RP2 coresを比較する場合は同じソースからcoresを別ビルドし、schedulerとTinyGo版を記録する。Piで接続を確認したのはPicoのみで、Pico 2/UNO/S3Aの接続・書き込みポートは未確認。対象のUSB経路とttyを毎回特定する。firmwareは1試行後に待機し続けるため試行間の再起動が必須。

## 1. 転送、ビルド、書き込み

Windows PowerShellで`cd C:\Users\user\work\tinygo-usb-test`から`s2/firmware/`、`s2/host/`をPiの`/home/user/cdctest/s2/`へ転送する。Piで`ssh user@192.168.0.52`後、以下をBashで実行する。比較するTinyGoの版を最初に固定する。

```sh
cd /home/user/cdctest
TINYGO=/usr/local/bin/tinygo  # 比較版が異なる場合は実パスへ置換
"$TINYGO" version
mkdir -p build
(cd s2/firmware && "$TINYGO" build -target=pico -scheduler=tasks -serial=usb -o ../../build/s2-pico-tasks.uf2 .)
/usr/local/go/bin/go -C s2/host build -o ../../build/s2-host .
sha256sum build/s2-pico-tasks.uf2 build/s2-host
```

Pico 2では`-target=pico2`と別UF2名を使う。M5Stamp S3AではREADMEの`-target=m5stamp-s3a`とTinyGoのESP32 flash helperを使い、対象のプログラミングポートを確認する。現在S3Aの実機手順は未確認。Pico系ではBOOTSELのID、volume、物理ポートを共通手順で確認してからUF2をコピーし、再列挙・tty権限を検査する。

### 全targetのビルド・書き込み条件

上のPiコマンドはPico/tasksの例。RP2 cores、Pico 2、UNOはWindows PowerShellで次を実行する。UNOは`-serial=usb`を指定する。UNOの受信済みバイトの詳細保存はRAMに合わせて先頭16 KiBまでだが、**全受信バイトの計数・照合と判定条件は同じ**である。`-detail`時は切り捨て量を記録し、保存した範囲だけを比較する。省略された末尾を受信欠落として扱わない。

```powershell
cd C:\Users\user\work\tinygo-usb-test
$target='pico2'                 # pico / pico2 / arduino-uno-r4-wifi
$scheduler='cores'             # RP2: tasks/cores、UNO: tasks
$ext=if($target -eq 'arduino-uno-r4-wifi'){'bin'}else{'uf2'}
New-Item -ItemType Directory -Force .\build | Out-Null
$artifact="$(Get-Location)\build\s2-${target}-${scheduler}.${ext}"
$opts=@('build',"-target=$target","-scheduler=$scheduler",'-serial=usb','-o',$artifact,'.')
Push-Location .\s2\firmware
try { & ..\..\..\tinygo\build\tinygo.exe @opts; if($LASTEXITCODE -ne 0){throw 'build failed'} } finally { Pop-Location }
Get-FileHash $artifact -Algorithm SHA256
ssh user@192.168.0.52 'mkdir -p /home/user/cdctest/build'
scp $artifact user@192.168.0.52:/home/user/cdctest/build/
```

RP2は対象ボードのBOOTSEL ID、物理ポート、mountpointを確認してからUF2をコピーする。UNOはRESETを2回押し、確認済みのArduino版bossacでBINを書き込む。両経路とも[共通手順](../TEST-PROCEDURE.md#5-mcu識別書き込み再列挙)の再列挙とtty権限確認を行う。単発・反復は下記の同じホストコマンドを使い、毎試行前の対象ボード再起動と新しいttyの確認を継続する。

## 2. 単発と反復

PiのBashで`cd /home/user/cdctest`から実行する。`PORT`は確認したtty。3条件は**それぞれ独立**して実行する。

```sh
PORT=/dev/ttyACM0  # 実際のttyに置換
./build/s2-host -port "$PORT" -size 64 -pause-ms 0
./build/s2-host -port "$PORT" -size 20000 -pause-ms 0
./build/s2-host -port "$PORT" -size 20000 -pause-ms 20
```

firmwareは1条件を実行した後に待機する。次の条件・次の試行の前には対象ボードを再起動し、同じポートとtty権限を再確認する。Pico系は確認済みBOOTSELから同じUF2を書き込めるが、USB電源切替や別ボードへの書込みを推測しない。反復するなら各条件について「再起動→ホストを1回実行→ログ保存→判定」の順を指定回数繰り返す。ホストに`-count`はない。異常試行の自動再実行をしない。

## 3. 判定と保存

正常出力例：`Sent : 20000`、`Received : 20000`、`Mismatch : 0`、`Result : PASS`。受信数と全バイトが一致すればPASS。短い結果はDATA LOSS、長い結果はCOUNT MISMATCH、同数で不一致ならDATA CORRUPTION、期限超過はTIMEOUT、通信/形式エラーはERROR。中断した全体実行はABORTEDとして完了数を別記する。S2ホストはCSVを作らないので、条件・試行ごとにconsoleログを`s2/results/<run-id>/`へ保存し、日時・条件・終了コード・結果を一覧CSVに記録する。`-detail`を使うと`s2-sent.bin`/`s2-received.bin`が作られるため、次の試行より前に固有名で保存する。

# T16 実行手順

目的：Bus Resetで構成・Interface・Remote Wakeup・論理Halt・CDC準備・非EP0状態が初期化され、再構成後のCDCが復旧することを検証する。RP2 coresではCDC Write呼び出し中のResetも独立して確認する。[README.md](README.md)、[REPORT.md](REPORT.md)、[共通手順](../TEST-PROCEDURE.md)を参照する。

## 事前条件・対象・機材

Pico (RP2040)とPico 2 (RP2350)はtasks/cores、UNO R4 WiFi (RA4M1)はtasks。91構成のうちT16はこの5構成で、各構成のfirmwareとmanifestを別に作る。対象1台、USBデータケーブル、対応するTinyGo開発版とソース、Pi上のGo・Cコンパイラ・`pkg-config`・libusb開発ファイルが必要。GP28（RP2）またはUNOの内蔵LEDは心拍であり、PASSの証拠ではない。現在の接続はPicoで、他2台は未接続。UNOの書込み用bossacも未確認。Piの安定版TinyGo 0.44.0で今回の修正版firmwareを作ったことにはならない。

## 1. Windowsでfirmware・manifestを作る

Windows PowerShellでリポジトリルートから実行。使用するTinyGoのソースとcompilerが一致することを確認する。下はPico tasksの例。Pico coresは`-Scheduler cores`、Pico 2は`-Target pico2`、UNOは`-Target arduino-uno-r4-wifi -Scheduler tasks`で別々に実行する。最適化は指定せずデフォルトにする。scriptはBuildID、TinyGo差分、compiler/fixture/firmwareのハッシュをmanifestに記録する。

```powershell
cd C:\Users\user\work\tinygo-usb-test
./t16/build-firmware.ps1 -Target pico -Scheduler tasks -TinyGoRoot ../tinygo -Compiler ../tinygo/build/tinygo.exe -OutDir ./build/t16-manual
Get-ChildItem .\build\t16-manual\*.json
Get-FileHash .\build\t16-manual\*.uf2 -Algorithm SHA256
ssh user@192.168.0.52 'mkdir -p /home/user/cdctest/t16/pc /home/user/cdctest/build/t16-manual'
scp .\t16\go.mod user@192.168.0.52:/home/user/cdctest/t16/
scp .\t16\pc\*.go user@192.168.0.52:/home/user/cdctest/t16/pc/
scp .\build\t16-manual\*.uf2 .\build\t16-manual\*.json user@192.168.0.52:/home/user/cdctest/build/t16-manual/
```

`build-firmware.ps1`はソースrevisionと未コミット差分を**読み取って**manifestへ記録する。WindowsとPiの成果物SHA-256を照合し、対象とschedulerをmanifestで確認する。作業中の別の変更でsourceとcompilerが変われば旧manifestを流用しない。

## 2. Piでホストをビルドし対象へ書き込む

PiのBashで`ssh user@192.168.0.52`、`cd /home/user/cdctest/t16`。`/usr/local/go/bin/go build -o /home/user/cdctest/build/t16-pc ./pc`でLinux用ホストをビルドしハッシュを保存する。Pico/Pico 2はBOOTSELのID、volumeと物理ポートを確認してから、選んだmanifestと一致するUF2をコピーする。UNOはRESETを2回押しbootloaderを確認、Arduino版bossacでprobeしてからBINを転送する。[共通の識別・書込み手順](../TEST-PROCEDURE.md#5-mcu識別書き込み再列挙)を省略しない。

```sh
cd /home/user/cdctest/t16
/usr/local/go/bin/go build -o /home/user/cdctest/build/t16-pc ./pc
sha256sum /home/user/cdctest/build/t16-pc
cd /home/user/cdctest/build/t16-manual
python3 -c 'import hashlib,json,pathlib,sys; m=json.load(open(sys.argv[1])); a=hashlib.sha256(pathlib.Path(sys.argv[2]).read_bytes()).hexdigest(); assert a==m["FirmwareSHA256"]' t16-pico-tasks-BUILDID.json t16-pico-tasks-BUILDID.uf2
# 上の2ファイル名を実際のBuildIDで置換し、BOOTSELの識別後にUF2をコピー
```

書込み後に`udevadm settle --timeout=15`、同じ物理USBポートの`cafe:5a16`、USBノードの読み書き権限を確認する。T16の`-port`は`/dev/ttyACM0`ではなくLinuxの物理ポート表記（例`1-1.2`）。ホストは各試行で実機BuildIDとmanifestを照合する。

## 3. 単発、正式反復、試行間状態

PiのBashで実行。`manifest`は書き込んだfirmwareに一致する実ファイルへ、`port`は確認した物理ポートへ置換する。異なる実行ごとに新規`-out`を指定し、consoleログを保存する。

```sh
cd /home/user/cdctest/t16
manifest=/home/user/cdctest/build/t16-manual/t16-pico-tasks-BUILDID.json
port=1-1.2
sudo -n /home/user/cdctest/build/t16-pc -manifest "$manifest" -port "$port" -count 1 -out results/manual-tasks-single
sudo -n /home/user/cdctest/build/t16-pc -manifest "$manifest" -port "$port" -count 100 -out results/manual-tasks-repeat
```

coresではcores用のUF2/manifestへ書き換えてから通常試験を実行する。競合試験は同じcores firmwareで`-cdc-tx-reset`を指定する。厳密に**NOT_TESTEDでも即停止**する反復では`-count 1`を1回ずつ呼び、各回のCSVと`RESULT`を見てから次を開始する（hostの`-count 100 -cdc-tx-reset`は競合未成立だけのNOT_TESTEDを条件付きで継続する仕様）。例：

```sh
manifest=/home/user/cdctest/build/t16-manual/t16-pico-cores-BUILDID.json
sudo -n /home/user/cdctest/build/t16-pc -manifest "$manifest" -port "$port" -count 1 -out results/manual-cores-normal
sudo -n /home/user/cdctest/build/t16-pc -manifest "$manifest" -port "$port" -count 1 -cdc-tx-reset -out results/manual-cores-contention
```

通常試行は同じfirmwareで連続可能。RP2の通常試行は必要ならReset前に最大2回の追加CDCエコーを行い、PID事前条件が成立しなければResetせずNOT_TESTED。競合試行は正常復旧後も内部の個々の臨界処理の重なりまでは証明しない。試行終了後のポート、実機BuildID、前回writerの終了を確認する。異常試行の自動再実行や勝手なfirmware再書込みは行わない。

## 4. 判定、異常時、保存

正常出力例は`[1/1] PASS <elapsed>`、`RESULT PASS`、CSVパス。構成0、class stop、Interface/Halt/Wakeup/クラス準備の解除、非EP0無効化、再構成状態、CDCエコーの個別判定をCSVで確認する。競合ではWrite戻り値、旧データ識別、新エコー、Write呼出区間とclass stop callbackの重なりを別に読む。生のEP0 STALL bitや無効化済みbuffer残値だけでFAILにしない。有効な不一致はFAIL、期限超過はTIMEOUT、観測不良はERROR、刺激不足はNOT_TESTED、実行中断はABORTED。非PASSなら停止して状態とログを保存する。

保存先は`t16/results/<新規run-id>/`。CSV、console、manifest、UF2/BIN、firmware/host SHA-256、使用compiler版、物理ポート、USB再列挙・権限の記録を同じrunに残す。以前の[REPORT.md](REPORT.md)や既存結果は上書きしない。

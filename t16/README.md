# T16 Bus Reset State Initialization Test

構成済みの USB CDC 装置に Linux からポートリセットを 1 回発行し、旧構成の解放と復旧を確認する。既定は通常試行。Pico／Pico 2 の cores では `-cdc-tx-reset` を指定すると、同じファームウェアとホストバイナリで CDC 書き込みとの競合試行を独立して実行できる。旧版の手順・結果は [REPORT.md](REPORT.md) と既存 CSV に対応する。

| フェーズ | 刺激・観測 | 判定 |
| --- | --- | --- |
| リセット前 | 構成 1、CDC クラス制御と nonce 付きエコー。fixture の vendor interface 2 を alternate 1 に選択し、広告済みの Remote Wakeup と bulk IN の論理 Halt を設定する。 | 旧値が初期値と異なることを同じ試行の標本で確認する。論理 Halt はパイプ上の STALL を示さない。 |
| Default 標本 | arm から 5 秒以内に RP2 のアドレス 0 または RA4M1 の DVSQ Default を検出し、対応するリセット／状態変化の通知が保留されていないことを採取の前後で確認する。 | class stop を独立判定する。構成・alternate が 0、Remote Wakeup enable・論理 Halt・クラス準備が false。RP2 の CDC 3 方向が無効、RA4M1 の data pipe 管理と IRQ マスクが解除。 |
| 最初のクラス start | 再構成の lifecycle callback で標本を保存する。 | 構成 1、準備済み、CDC EP／pipe 復帰。RP2 の IN 制御語が空、OUT が長さ 64・AVAILABLE・DATA0、内部 PID の初期化状態。旧 bulk PID が初期値と異なる場合に PID を判定する。 |
| 再構成後 | Linux 復元後の構成・構成記述子、CDC ラインコーディングと別ペイロードのエコー。 | 構成 1、同一記述子、要求した CDC 設定、同一試行の 16 バイトの完全一致。 |

Default の保存値は ISR 終了マーカーではない。標本が得られない場合や停止通知が複数の場合は ERROR。有効な構成済み→Default の標本で class stop が 0 回なら FAIL。USB 上の DATA0 と Remote Wakeup 信号には独立した観測が必要で、RA4M1 の DATA0 未観測は診断値として記録する。RA4M1 の DCP（pipe 0）用割り込み、無効化後の非 EP0 バッファ残値、EP0 STALL 生ビットの残留は単独で FAIL にしない。 [USB 2.0 Specification](https://www.usb.org/document-library/usb-20-specification) · [libusb Device handling](https://libusb.sourceforge.io/api-1.0/group__libusb__dev.html)

PASS は定義した必須項目に有効な証拠が揃い全て一致した場合。FAIL は有効な観測の不一致。TIMEOUT は刺激後の転送期限超過。ERROR は対象・計測・前提を確定できない場合。ABORTED は未完了試行への中断。NOT_TESTED は旧値の成立や刺激・観測の証拠が不足した項目。CSV には各項目と試行集約を保存する。同期 libusb ポートリセットは OS から戻るまでキャンセルできない。通常の control/bulk は 1.5 秒。

## ビルドと実行

対応は Pico／Pico 2 の tasks/cores と UNO R4 WiFi の tasks。ファームウェアは `t16/firmware/`、ホストは `t16/pc/`。PowerShell でリポジトリのルートから実行し、書き込み前に manifest の FirmwareSHA256 と UF2/BIN のハッシュを照合する。TinyGo の HEAD、追跡ファイル差分、コンパイラ、fixture ソース、成果物のハッシュを出力する。差分本体は出力先の .tinygo.diff に保存される。

~~~powershell
./t16/build-firmware.ps1 -Target pico -Scheduler tasks -TinyGoRoot ../tinygo -Compiler ../tinygo/build/tinygo.exe -OutDir ./build/t16
~~~

Linux ホストには Go 1.23 以上、C コンパイラ、libusb-1.0 の開発ファイルが必要。対象ファームウェアを書き込み、物理ポートを確認し、シリアルモニタを閉じる。manifest は生成されたファイル名を指定する。

~~~sh
(cd t16 && go build -o /tmp/t16-pc ./pc)
sudo /tmp/t16-pc -manifest build-manifest.json -port 1-1.2 -count 1
~~~

試行ごとに nonce を生成し、旧 CDC データは捨てず不一致を検出する。CSV は新規作成し、異常後に追試リセットを発行しない。Pico／Pico 2 は GP28、UNO R4 WiFi はボード LED をハートビートに使う。

## CDC 送信とリセットの競合試行

上のビルドで `-Target pico` または `pico2` と `-Scheduler cores` を使用する。対応する manifest を指定し、通常試行と別に実行する。

~~~sh
sudo /tmp/t16-pc -manifest build-manifest-cores.json -port 1-1.2 -count 1 -cdc-tx-reset
~~~

- core 0 が USB IRQ と採取を担当する。arm 後に core 1 の writer を起動し、ホストがその試行の nonce を持つ 16 バイトを受信した直後にリセットを要求する。writer は 16 バイトを 1 回ずつ、500 µs の間隔で最大 16 回送る。投入窓は最大 500 ms で、class stop または Write の異常で次の投入を止める。進行中の Write は TinyGo の終了条件に従う。競合成立率は実機未測定。
- 競合項目の PASS には、有効な Default 標本と、それまでに観測した一度の class stop が当該 writer の Write 呼び出しの前後区間に入った証拠が必要。重なりが得られなければ NOT_TESTED、標本欠落や複数の停止によって順序を確定できなければ ERROR。標本は API 試行区間の証拠であり、バス上の送信や DPRAM アクセスとの重なりを示さない。競合試行では core 1 と共有される非 EP0 バッファと PID を採取しない。
- 論理状態の解除、writer の終了と Write 戻り値・エラー、再構成後の CDC エコーも検査する。Write が返した総バイト数とエラーを CSV に記録する。この数は USB 上での受信量とは別。復旧時の既知 writer フレームを記録し、リセット前受信分を含めて上限を照合する。未知の内容は不一致、1.5 秒の受信窓内に新エコーが来なければ TIMEOUT。
- CSV の `mode` とファイル名で `normal` と `cdc-tx-reset` を区別する。通常試行の合否は競合の成立有無に依存しない。競合項目だけが NOT_TESTED で、writer 終了、新エコー、ほかの必須項目が確認済みなら、指定試行数まで反復を続ける。未成立の試行は集計上も NOT_TESTED のまま。

## 診断プロトコル

VID:PID は cafe:5a16。診断要求の wIndex は 2。RP2 cores の main は USB IRQ 所有の core 0 に固定される。arm、採取、読み出しは同コアで直列化し、MMIO の複数レジスタは順次読み出す。

| bmRequestType:bRequest | wValue、応答長、内容 |
| --- | --- |
| c0:51 | 0、64 B。ASCII の試験番号・空白・build ID と NUL padding。 |
| 40:54〜57 | 64-bit nonce の下位 16-bit ワードから順に wValue へ。データなし。最後の応答前にスロット 0 を保存して arm。 |
| c0:52 | 0〜2、56 B。スロット 0 は初期、1 は Default、2 は最初のクラス start。 |
| 40:5a | 0、データなし。RP2 cores で arm した試行の core 1 CDC writer の起動を要求。 |
| c0:5b | 0、56 B。競合試行の writer 状態。magic は T16W、offset 4 は nonce、12 は終了フラグ、13 は復帰回数、14 は uint16 の総報告バイト数、16 は短い書き込み・エラーのフラグ、24 以降はエラーの先頭 32 バイト。復帰回数以降は終了後に公開する。 |

v3 標本の magic は 54 31 36 03、offset 4 に uint64 nonce、12 にスロット、13 に構成、14 に alternate、15 に Ready/Halt/Wake/stop/Write bracket/競合試行の順に bit を記録する。16 はコントローラ状態、17 はレイアウト（RP2=1、RA4M1=2）、23 は Default 採取までの class stop 回数（最大 2）。競合試行では 48 に Write から復帰した回数を格納する。offset 20〜22 は予約領域。整数は little endian。

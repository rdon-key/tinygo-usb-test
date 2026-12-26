# T16 Bus Reset State Initialization Test

構成済みの USB CDC 装置に Linux からポートリセットを 1 回発行し、旧構成の解放と復旧を確認する。既定は通常試行。Pico／Pico 2 の cores では `-cdc-tx-reset` を指定すると、同じファームウェアとホストバイナリで CDC 書き込みとの競合試行を独立して実行できる。旧版の手順・結果は [REPORT.md](REPORT.md) と既存 CSV に対応する。

| フェーズ | 刺激・観測 | 判定 |
| --- | --- | --- |
| リセット前 | 構成 1、CDC クラス制御と nonce 付きエコー。fixture の vendor interface 2 を alternate 1 に選択し、広告済みの Remote Wakeup と bulk IN の論理 Halt を設定する。 | 旧値が初期値と異なることを同じ試行の標本で確認する。論理 Halt はパイプ上の STALL を示さない。 |
| Default 標本 | arm から 5 秒以内に RP2 のアドレス 0 または RA4M1 の DVSQ Default を検出し、対応するリセット／状態変化の通知が保留されていないことを採取の前後で確認する。 | class stop を独立判定する。構成・alternate が 0、Remote Wakeup enable・論理 Halt・クラス準備が false。RP2 の CDC 3 方向が無効、RA4M1 の data pipe 管理と IRQ マスクが解除。 |
| 最初のクラス start | 再構成の lifecycle callback で標本を保存する。 | 構成 1、準備済み、CDC EP／pipe 復帰。RP2 の IN 制御語が空、OUT が長さ 64・AVAILABLE・DATA0、内部 PID の初期化状態。通常試行では Reset 前に旧 bulk PID が初期値と異なることを確認してから、再構成時の PID を判定する。 |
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

RP2 の通常試行では、最初の CDC エコー後に arm して Reset 前の PID 標本を読む。旧 bulk PID bit (`0x30`) が初期値と同じ場合は、試行 nonce を含む別内容の 16 B CDC エコーを最大 2 回追加する。各エコーの完全一致を確認してから同じ試行を再 arm し、slot 0 を採取し直す。非初期の PID を確認できなければ Reset を発行せず、`RP2 bulk PID precondition=NOT_TESTED` とする。PID レジスタは直接書き換えない。再構成時の期待値 `0x07` と初期化の判定条件は維持する。追加転送は cores の競合試行および RA4M1 には適用しない。

## CDC 送信とリセットの競合試行

上のビルドで `-Target pico` または `pico2` と `-Scheduler cores` を使用する。対応する manifest を指定し、通常試行と別に実行する。

~~~sh
sudo /tmp/t16-pc -manifest build-manifest-cores.json -port 1-1.2 -count 1 -cdc-tx-reset
~~~

- core 0 が USB IRQ と採取を担当する。arm 後、core 1 は nonce 付き 16 B フレームを 34 件連結した 544 B を単一の `machine.Serial.Write` に渡す。これは TinyGo の CDC TX リング 512 B より大きい。ホストは writer 起動後、Reset までは CDC Bulk IN を発行せず、EP0 診断応答で同じ Write の進行中状態を 2 ms 以上離して 2 回確認する。確認期限は 1.5 秒。成立しなければリセットを発行せず NOT_TESTED とし、試行を継続しない。Bulk IN がない間のリング満杯はコードと容量からの推論であり、内部の空き容量を直接測定していない。
- core 1 の Write 呼び出し前後と core 0 の試験用 class stop callback で、共通の `time.Now` からマイクロ秒の下位 32 bit を採る。callback は TinyGo CDC の stop 後に呼ばれる。競合項目の PASS には、有効な Default 標本、class stop 1 回、callback での進行中 bit、および wrap を考慮して Write 前後に入る callback 時刻が必要。満たさなければ NOT_TESTED、標本・時刻の欠落や複数 stop は ERROR。これは Write API の呼び出し区間の観測であり、CDC 内部の critical section、DPRAM 操作、バス上の転送と同一視しない。内部競合は独立した計測がないため NOT_TESTED と記録する。競合試行では core 1 と共有される非 EP0 バッファと PID を採取しない。
- ホストは Reset 呼び出しの開始・終了を RFC 3339 と単調経過時間で記録する。ホストとデバイスの時計を同期していないため、両者の絶対時刻を直接比較しない。Reset 後は構成と CDC ラインを復元し、最大 34 件・合計 544 B の旧データを nonce と内容で識別しながら Bulk IN を読む。リングを排出しつつ EP0 で writer 終了、Write 戻り値・エラーを確認する。旧データ受信と新エコー照合は同じ受信フレーム組立器、合計 2 秒の受信期限を共有する。旧フレームを無条件に捨てず、未知の内容・上限超過は FAIL、期限超過は TIMEOUT。Write の戻りバイト数はバス上の受信量とは区別する。
- CSV の `mode` とファイル名で `normal` と `cdc-tx-reset` を区別する。通常試行の合否は競合の成立有無に依存しない。競合項目だけが NOT_TESTED で、writer 終了、新エコー、ほかの必須項目が確認済みなら、指定試行数まで反復を続ける。未成立の試行は集計上も NOT_TESTED のまま。

## 診断プロトコル

VID:PID は cafe:5a16。診断要求の wIndex は 2。RP2 cores の main は USB IRQ 所有の core 0 に固定される。arm、採取、読み出しは同コアで直列化し、MMIO の複数レジスタは順次読み出す。

| bmRequestType:bRequest | wValue、応答長、内容 |
| --- | --- |
| c0:51 | 0、64 B。ASCII の試験番号・空白・build ID と NUL padding。 |
| 40:54〜57 | 64-bit nonce の下位 16-bit ワードから順に wValue へ。データなし。最後の応答前にスロット 0 を保存して arm。 |
| c0:52 | 0〜2、56 B。スロット 0 は初期、1 は Default、2 は最初のクラス start。 |
| 40:5a | 0、データなし。RP2 cores で arm した試行の core 1 CDC writer の起動を要求。 |
| c0:5b | 0、56 B。競合試行の writer 状態。magic は T16W、offset 4 は nonce、12 は終了フラグ、13 は復帰回数（0 または 1）、14 は uint16 の報告バイト数、16 は短い書き込み・エラーのフラグ、17 は Write 進行中、18 は開始済み、19 は試験用 class stop callback 時刻の有効フラグ。20／24／28 は順に Write 開始／終了／callback の uint32 マイクロ秒 tick。32 以降はエラー先頭 24 B。進行中も状態と時刻を返し、戻り値・エラーは writer 終了後に公開する。 |

v3 標本の magic は 54 31 36 03、offset 4 に uint64 nonce、12 にスロット、13 に構成、14 に alternate、15 に Ready/Halt/Wake/stop/Write bracket/競合試行の順に bit を記録する。16 はコントローラ状態、17 はレイアウト（RP2=1、RA4M1=2）、23 は Default 採取までの class stop 回数（最大 2）。競合試行では 48 に Write から復帰した回数を格納する。offset 20〜22 は予約領域。整数は little endian。

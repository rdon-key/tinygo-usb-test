package protocol

import "encoding/binary"

const (
	VendorID  = 0xCAFE
	ProductID = 0x5A13
	Product   = "T13 Bulk OUT ZLP"

	BulkOut          = 0x01
	PacketSize       = 64
	RequestType      = 0xC1
	Arm              = 0x51
	Snapshot         = 0x52
	reportMagic      = "T13A"
	reportHeaderSize = 8
	reportCapacity   = 16
	ReportSize       = reportHeaderSize + reportCapacity
)

// Report holds the trial ID, total callback count, and first 16 lengths.
type Report [ReportSize]byte

func NewReport(id uint16) Report {
	var report Report
	copy(report[:4], reportMagic)
	binary.LittleEndian.PutUint16(report[4:6], id)
	return report
}

func (r *Report) Record(length int) {
	count := r.Count()
	if count < reportCapacity {
		r[reportHeaderSize+int(count)] = byte(length)
	}
	if count < 0xffff {
		binary.LittleEndian.PutUint16(r[6:8], count+1)
	}
}

func (r *Report) Valid(id uint16) bool {
	return string(r[:4]) == reportMagic && binary.LittleEndian.Uint16(r[4:6]) == id
}

func (r *Report) Count() uint16 {
	return binary.LittleEndian.Uint16(r[6:8])
}

func (r *Report) Lengths() []byte {
	count := int(r.Count())
	if count > reportCapacity {
		count = reportCapacity
	}
	return r[reportHeaderSize : reportHeaderSize+count]
}

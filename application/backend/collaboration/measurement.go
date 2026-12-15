package collaboration

import (
	"backend/secure"
	"encoding/hex"
	"errors"
	"math"
	"strconv"
	"strings"
)

type Measurement struct {
	Source    string  `json:"source"`
	Actor     string  `json:"actor"`
	Count     int     `json:"count"`
	Min       float64 `json:"min"`
	Max       float64 `json:"max"`
	PlainHash string  `json:"plainHash"`
}

func measurementNumber(v float64) string {
	if v == 0 {
		return "0"
	}
	return strings.TrimRight(strings.TrimRight(strconv.FormatFloat(v, 'f', 6, 64), "0"), ".")
}
func measurementDigest(m *Measurement) string {
	return secure.Digest(body([]string{m.Source, m.Actor, strconv.Itoa(m.Count), measurementNumber(m.Min), measurementNumber(m.Max), m.PlainHash}))
}
func validateMeasurement(m *Measurement, uid string) error {
	if m == nil || m.Source != "manual-csv" || m.Actor != uid || m.Count < 1 || m.Count > 1000000 || m.Min > m.Max || math.IsNaN(m.Min) || math.IsNaN(m.Max) || math.IsInf(m.Min, 0) || math.IsInf(m.Max, 0) || math.Abs(m.Min) > 1e6 || math.Abs(m.Max) > 1e6 {
		return errors.New("有效的物流账号测量摘要必填")
	}
	for _, v := range []float64{m.Min, m.Max} {
		if _, e := quantityUnits(math.Abs(v)); e != nil {
			return errors.New("温度最多保留六位小数")
		}
	}
	if hash, e := hex.DecodeString(m.PlainHash); e != nil || len(hash) != 32 {
		return errors.New("原始 CSV 的 SHA-256 摘要必填")
	}
	return nil
}
func outOfRange(b *Batch, d *Document) bool {
	return d.Measurement != nil && (d.Measurement.Min < b.MinTemp || d.Measurement.Max > b.MaxTemp)
}

package diagnostics

import (
	"math"
	"time"
)

type requestTiming struct {
	local int64
	cdp   *int64
}

func measureRequest(r request, now time.Time, timestamp *float64) requestTiming {
	var timing requestTiming
	if r.Started.IsZero() {
		return timing
	}
	timing.local = now.Sub(r.Started).Milliseconds()
	if r.CDPStarted != nil && timestamp != nil && *timestamp >= *r.CDPStarted {
		ms := int64(math.Round((*timestamp - *r.CDPStarted) * 1000))
		timing.cdp = &ms
	}
	return timing
}

func (t requestTiming) addTo(fields map[string]any) {
	fields["duration_ms"] = t.local
	if t.cdp != nil {
		fields["cdp_duration_ms"] = *t.cdp
		// The clocks have unrelated origins. Only the change in delivery lag is observable.
		fields["event_dispatch_delay_ms"] = t.local - *t.cdp
	}
}

func networkTimingEvidence(values map[string]float64) map[string]any {
	out := map[string]any{"available": len(values) > 0}
	for name, pair := range map[string][2]string{"dns_ms": {"dnsStart", "dnsEnd"}, "connect_ms": {"connectStart", "connectEnd"}, "tls_ms": {"sslStart", "sslEnd"}, "send_ms": {"sendStart", "sendEnd"}, "headers_ms": {"sendEnd", "receiveHeadersEnd"}} {
		start, a := values[pair[0]]
		end, b := values[pair[1]]
		if a && b && start >= 0 && end >= start {
			out[name] = end - start
		} else {
			out[name] = nil
		}
	}
	return out
}

package flows

import (
	"errors"
	"net/netip"
	"time"

	nf "github.com/netsampler/goflow2/v2/decoders/netflow"
)

// Source address + source ID identify v9 exporters. IPFIX also scopes the
// template to its UDP transport session. Each listener owns its own cache.
type templateKey struct {
	sender      netip.AddrPort
	domain      uint32
	version, id uint16
}
type cachedTemplate struct {
	value   any
	expires time.Time
}
type templates struct {
	current   netip.AddrPort
	now       time.Time
	nextSweep time.Time
	items     map[templateKey]cachedTemplate
}

const templateLimit = 2048

var errTemplate = errors.New("invalid flow templates or template limit exceeded")

func (t *templates) prepare(sender netip.AddrPort, now time.Time) {
	t.current, t.now = sender, now
	if t.items == nil {
		t.items = make(map[templateKey]cachedTemplate)
	}
	if !now.Before(t.nextSweep) {
		for k, v := range t.items {
			if !now.Before(v.expires) {
				delete(t.items, k)
			}
		}
		t.nextSweep = now.Add(time.Minute)
	}
}
func (t *templates) key(version uint16, domain uint32, id uint16) templateKey {
	sender := t.current
	if version == 9 {
		sender = netip.AddrPortFrom(sender.Addr(), 0)
	}
	return templateKey{sender, domain, version, id}
}
func (t *templates) GetTemplate(version uint16, domain uint32, id uint16) (any, error) {
	key := t.key(version, domain, id)
	if row, ok := t.items[key]; ok && t.now.Before(row.expires) {
		return row.value, nil
	}
	return nil, nf.ErrorTemplateNotFound
}
func (t *templates) AddTemplate(version uint16, domain uint32, id uint16, value any) error {
	var fields []nf.Field
	switch v := value.(type) {
	case nf.TemplateRecord:
		fields = v.Fields
	case nf.IPFIXOptionsTemplateRecord:
		fields = append(v.Scopes, v.Options...)
	case nf.NFv9OptionsTemplateRecord:
		fields = append(v.Scopes, v.Options...)
	default:
		return errTemplate
	}
	if id < 256 || len(fields) > 128 {
		return errTemplate
	}
	key := t.key(version, domain, id)
	if len(fields) == 0 {
		delete(t.items, key)
		return nil
	}
	for _, f := range fields {
		if f.Length == 0 {
			return errTemplate
		}
	}
	if _, ok := t.items[key]; !ok && len(t.items) >= templateLimit {
		return errTemplate
	}
	t.items[key] = cachedTemplate{value, t.now.Add(30 * time.Minute)}
	return nil
}
func (t *templates) RemoveTemplate(version uint16, domain uint32, id uint16) (any, error) {
	v, err := t.GetTemplate(version, domain, id)
	delete(t.items, t.key(version, domain, id))
	return v, err
}
func (t *templates) GetTemplates() nf.FlowBaseTemplateSet {
	out := make(nf.FlowBaseTemplateSet)
	for k, v := range t.items {
		if t.key(k.version, k.domain, k.id) == k && t.now.Before(v.expires) {
			out[uint64(k.version)<<48|uint64(k.domain)<<16|uint64(k.id)] = v.value
		}
	}
	return out
}

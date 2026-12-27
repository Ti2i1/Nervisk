package application

import (
	"errors"
	"flag"
	"fmt"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/monitor"
	"github.com/Ti2i1/SteadyNet/internal/storage"
)

type Options struct {
	Profile string
	Poll    monitor.PollConfig
	Storage storage.Budget
}

func Profile(name string) (Options, error) {
	c := Options{Profile: name, Poll: monitor.DefaultPollConfig(), Storage: storage.DefaultBudget()}
	switch name {
	case "small":
		c.Poll.Workers = 4
		c.Storage.CacheMiB = 4
		c.Storage.ArchiveDays = 14
		c.Storage.FlowHours = 12
	case "standard":
	case "large":
		c.Poll.Workers = 16
		c.Storage.CacheMiB = 32
		c.Storage.ArchiveDays = 90
		c.Storage.SensorDays = 30
		c.Storage.EventDays = 30
		c.Storage.FlowHours = 168
	default:
		return Options{}, errors.New("profile must be small, standard or large")
	}
	return c, nil
}

// Parse overrides separately so argument order never changes their meaning.
func ResourceFlags(fs *flag.FlagSet) func() (Options, error) {
	profile := fs.String("profile", "standard", "Resource profile (small, standard, large)")
	type field struct {
		name  string
		value *int
		dest  func(*Options) *int
	}
	var fields []field
	add := func(name, help string, dest func(*Options) *int) {
		fields = append(fields, field{name, fs.Int(name, 0, help+" (default from profile)"), dest})
	}
	add("workers", "Concurrent target checks, 1..32", func(c *Options) *int { return &c.Poll.Workers })
	add("max-targets", "Enrollment capacity, 1..1000", func(c *Options) *int { return &c.Poll.MaxTargets })
	add("cache-mib", "Writer cache in MiB", func(c *Options) *int { return &c.Storage.CacheMiB })
	add("reserve-mib", "Stop telemetry writes below this many free MiB", func(c *Options) *int { return &c.Storage.ReserveMiB })
	add("raw-days", "Raw port sample retention", func(c *Options) *int { return &c.Storage.RawDays })
	add("archive-days", "Total port history including hourly aggregates", func(c *Options) *int { return &c.Storage.ArchiveDays })
	add("sensor-days", "Sensor retention", func(c *Options) *int { return &c.Storage.SensorDays })
	add("event-days", "Event retention", func(c *Options) *int { return &c.Storage.EventDays })
	add("health-days", "Hourly availability retention", func(c *Options) *int { return &c.Storage.HealthDays })
	add("alarm-days", "Closed alarms and completed maintenance retention", func(c *Options) *int { return &c.Storage.AlarmDays })
	add("flow-hours", "Flow archive retention", func(c *Options) *int { return &c.Storage.FlowHours })
	timeout := fs.Duration("poll-timeout", 20*time.Second, "Upper bound per check (also limited by the target interval)")
	backoff := fs.Duration("max-backoff", 5*time.Minute, "Maximum retry backoff (at least the target interval)")
	return func() (Options, error) {
		c, err := Profile(*profile)
		if err != nil {
			return c, err
		}
		seen := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { seen[f.Name] = true })
		for _, field := range fields {
			if seen[field.name] {
				if *field.value < 1 {
					return c, fmt.Errorf("-%s must be positive", field.name)
				}
				*field.dest(&c) = *field.value
			}
		}
		c.Poll.Timeout, c.Poll.MaxBackoff = *timeout, *backoff
		return c, errors.Join(c.Poll.Validate(), c.Storage.Validate())
	}
}

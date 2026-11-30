// Package realtimeusage answers the organization-wide real-time usage
// reports from the usage buckets (lago RealtimeUsage::Reports, v1.56.0):
// the events ingested per period, and the units of the billable metrics
// the buckets serve per period and per dimension, a dimension being the
// values of a charge filter and of its pricing group keys.
//
// Lago's buckets are written by a stream per served charge and carry the
// charge, the charge filter and the grouped values. Tanvo's are declared
// per metric and keyed by property values (parity §1.18), so the reports
// read, for every subscription with usage, the charge its plan prices the
// metric with, filter by filter, and group on the filter's pricing group
// keys. Every subscription is aggregated as its metric aggregates (a sum,
// a max of the bucket maxima, the value of the latest bucket), then the
// subscriptions add up, as billing reads each subscription on its own.
package realtimeusage

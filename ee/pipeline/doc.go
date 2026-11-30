// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package pipeline is the module of tanvo-pipeline, the warehouse sync
// (architecture §14.4): it copies the core's export views and their
// deletion records incrementally to customer data warehouses, S3 as
// Parquet, BigQuery, Snowflake and ClickHouse.
package pipeline

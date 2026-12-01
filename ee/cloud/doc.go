// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package cloud is Tanvo Cloud's own layer (cloud §13.4): what only the
// Cloud needs, beside cells that are ordinary Tanvo installations.
//
// The subpackages split it: registry reads and validates the region and
// cell registries; placement chooses the cell of a new organization from
// the cells' declared capacity and measured load; directory keeps the
// control plane's organizations, global claims and change feed in
// PostgreSQL; controlplane serves them; router routes a region's API
// requests to their cells; move orchestrates organization moves over the
// cells' CellAdminService; metering sends the cells' usage to Tanvo
// Cloud's own billing.
package cloud

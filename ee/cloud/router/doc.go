// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package router is Tanvo Cloud's regional router (cloud §5.4): a
// stateless proxy in front of a region's cells. It holds the region's
// organization directory in memory, following the control plane's change
// feed, and for each request finds the organization the credential, header
// or path names in clear (cloud §5.3), refuses an organization of another
// region, applies the organization's rate and size limits, and forwards
// the request to its cell with the placement epoch the cell fences on
// (cloud §7.3). A request naming no organization goes to identity.
package router

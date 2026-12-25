// Package decider holds the Decider of the reference CSMS.
//
// The engine asks its CSMS for every business answer through the Decider
// API: may this identifier charge, how does the CSMS answer this
// BootNotification. The engine itself decides nothing that the spec leaves
// to the CSMS; when no Decider answers in time, it sends the fallback the
// spec defines for that message.
//
// This package is the logic behind the reference CSMS's Decider. Today it
// answers two questions: the authorization of an identifier, from the token
// table of package token, and what a station gets when it boots, from package
// boot. It knows no wire format: the gRPC adapter of each
// OCPP version, built on the Decider API of github.com/evcorehq/ocppapi,
// calls it and turns its answer into that version's message. Package
// github.com/evcorehq/reference-csms/decider/ocpp16 is the adapter of OCPP
// 1.6, package github.com/evcorehq/reference-csms/decider/ocpp201 the one of
// OCPP 2.0.1, and package github.com/evcorehq/reference-csms/decider/ocpp21
// the one of OCPP 2.1.
package decider

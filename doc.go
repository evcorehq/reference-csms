// Package referencecsms is a small CSMS on top of the evcore OCPP engine: a
// Decider with a token table, a token API and operator commands.
//
// The engine speaks OCPP with the Charging Stations and gives no business
// answer of its own. It asks its CSMS through the Decider API of
// github.com/evcorehq/ocppapi: may this idTag (OCPP 1.6) or idToken (OCPP
// 2.0.1 and 2.1) charge? This module is the smallest CSMS that answers. It
// uses only the public APIs of ocppapi, so it shows what any CSMS needs to
// run on the engine.
//
// The root package holds only this overview. The program is
// cmd/reference-csms; its parts are sub-packages.
package referencecsms

// Package tokenapi serves the token API of the reference CSMS over HTTP.
//
// The token API manages the token table of package token: the identifiers
// that drivers present (idTag in OCPP 1.6, idToken in OCPP 2.0.1 and 2.1)
// and the authorization status the operator gives each one. An operator,
// or a test rig that plays the operator, provisions tokens through it
// before a driver charges.
//
// The API speaks JSON. A token is an object with its id and its status:
//
//	{"id": "CARD-1", "status": "Accepted"}
//
// A token of a group also has groupId, the parentIdTag of OCPP 1.6 and the
// groupIdToken of OCPP 2.0.1 and 2.1.
//
// The routes are:
//
//	GET    /tokens       200 with every token, ordered by id in lower case
//	GET    /tokens/{id}  200 with the token, 404 when there is none
//	PUT    /tokens/{id}  200 with the token it stored: adds the token, or
//	                     replaces the one with the same id; the body is
//	                     {"status": "..."}, with groupId for a token of a
//	                     group
//	DELETE /tokens/{id}  204, 404 when there is none
//
// The id in the path is percent-encoded, so an id that holds a slash or a
// space still fits in one path segment. Ids are case insensitive, as idTag
// and idToken are: PUT /tokens/card-1 replaces CARD-1 and keeps the new
// case. A status is one of Accepted, Blocked, Expired and Invalid.
//
// A request the API refuses gets a JSON object with one member, error:
// 400 for an invalid id, status or body, 404 for an unknown id, 405 for a
// method the route does not have, 413 for a body over 1 KiB and 500 when
// the store fails. The text of a 500 never holds the store's error, which
// can name the database; the API logs nothing and returns only that the
// store failed.
//
// The API has no authentication and no TLS. Serve it only on a trusted
// network, such as a test rig or the host of a demo: anyone who reaches it
// can give any token any status.
package tokenapi

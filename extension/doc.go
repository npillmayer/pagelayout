// Package extension exposes immutable prepared content and finite filling for
// client-defined layout algorithms. Whole material and exact remainders share
// the Content abstraction; Selection couples frozen output with its exact rest.
// Content.Items exposes immutable inspection handles for the immediate normalized
// children still available, preserving source ordinals and continuation facts.
// Item.Content extracts whole or continued block and paragraph items for bounded filling.
//
// The host supplies a matching preparation/session pair and an explicit fitting
// backend to NewLayoutService. The service borrows these resources and owns its
// fitter cache. Serialize all use of the service and of shared preparation or
// backend services, including Close. Copies of a service share its lifecycle.
// Content, Item and Selection retain no service, session, or backend. Frozen fragments
// remain usable after execution closes while borrowed rendering resources remain
// valid. Remainders require their originating live service to resume.
//
// Dimensions are CSS pixels. This package delegates source styling, preparation,
// geometry and fitting to their owning packages; it supplies no layout language,
// composition operation, or page-selection policy.
package extension

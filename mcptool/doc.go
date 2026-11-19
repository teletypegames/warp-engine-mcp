// Package mcptool holds what the tools of this module share: the [Tool] pair
// of definition and handler, small JSON Schema builders ([Schema], [String],
// [Integer], [Boolean], [Enum]), the [Hints] annotations, argument decoding
// ([Args], [Scalar]) and the result shapes ([JSON], [RawJSON], [Text], [Error]).
//
// A handler made with [Func] never returns a protocol error: whatever goes
// wrong, from a missing argument to a 422 of the server, comes back as an
// error result the model can read and act on.
package mcptool

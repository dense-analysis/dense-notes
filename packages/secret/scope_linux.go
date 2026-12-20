//go:build goexperiment.runtimesecret

package secret

import "runtime/secret"

// On supported Go builds, also erase temporary stack/register storage
// and mark heap temporaries for erasure during garbage collection.
func sensitive(f func()) { secret.Do(f) }

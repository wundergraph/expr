//go:build expr_no_reflect

package runtime

// ReflectMethods is disabled so the linker can drop unused exported methods.
const ReflectMethods = false

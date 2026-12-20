//go:build !reasonr_brnone

package codegen

// fuseNone: an opt.isnone and the br after it stay two instructions; built
// with the framework's build flag reasonr_brnone they are one, br.none or
// br.some (compiler plan 0056, F2), which engines before 0.7.11 cannot run.
const fuseNone = false

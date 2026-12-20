//go:build reasonr_brnone

package codegen

// fuseNone: an opt.isnone and the br after it are one instruction, br.none
// or br.some (the build flag reasonr_brnone, compiler plan 0056, F2).
const fuseNone = true

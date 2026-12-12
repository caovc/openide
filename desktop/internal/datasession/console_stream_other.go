//go:build !unix

package datasession

import "os"

const consoleReadFlags = os.O_RDONLY

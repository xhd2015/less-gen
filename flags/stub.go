package flags

import lessflags "github.com/xhd2015/less-flags"

type Builder = lessflags.Builder
type FlagSpec = lessflags.FlagSpec
type FlagType = lessflags.FlagType

var ErrHelp = lessflags.ErrHelp

const (
	FlagTypeString      = lessflags.FlagTypeString
	FlagTypeDuration    = lessflags.FlagTypeDuration
	FlagTypeInt         = lessflags.FlagTypeInt
	FlagTypeStringSlice = lessflags.FlagTypeStringSlice
	FlagTypeBool        = lessflags.FlagTypeBool
)

func New() *Builder { return lessflags.New() }

func String(names string, target interface{}) *Builder       { return lessflags.String(names, target) }
func Bool(names string, target interface{}) *Builder         { return lessflags.Bool(names, target) }
func Duration(names string, target interface{}) *Builder     { return lessflags.Duration(names, target) }
func Int(names string, target interface{}) *Builder          { return lessflags.Int(names, target) }
func StringSlice(names string, target interface{}) *Builder  { return lessflags.StringSlice(names, target) }
func Help(names string, helpText string) *Builder            { return lessflags.Help(names, helpText) }
func HelpFunc(names string, helpFunc func()) *Builder        { return lessflags.HelpFunc(names, helpFunc) }

func ParseIndex(args []string, i *int) (string, func() (string, bool)) {
	return lessflags.ParseIndex(args, i)
}

func OnlyArg(args []string) (string, error) { return lessflags.OnlyArg(args) }

# Duh

A `du`-like tool that shows the size of files and directories in a live terminal histogram. Bars compare items at the top level, and the total includes files in subdirectories.

## Install

```sh
go install github.com/mtibben/duh@latest
```

Run `duh` to scan the current directory, or pass a path such as `duh ~/Downloads`.
If a file or subdirectory can’t be scanned, `duh` reports it on stderr and continues. Totals reflect the entries it could scan.

Run `duh -i ~/Downloads` to browse the histogram after the scan finishes. Use ↑ and ↓ to select a row, Enter to expand or collapse a directory, ← to collapse or move to its parent, and `q` to quit.

## Example

```
$ duh ~
                 ####     6.3G   Dropbox
                 ####     6.3G   Projects
                 ####     6.5G   Pictures
                #####     9.2G   Downloads
        #############    23.8G   Library
    #################    30.8G   Music
 ####################    38.2G   VirtualBox VMs
               TOTAL:   137.7G   (827784 files)
```

## Development

Use Go 1.27.4 or newer and [golangci-lint](https://golangci-lint.run/docs/welcome/install/) v2.15.0.

```sh
go test ./...
golangci-lint run
```

## TODO

 - colour
 - globbing

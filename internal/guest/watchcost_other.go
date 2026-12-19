//go:build !darwin

package guest

// watchCost is the share of the watch budget for one directory. inotify
// needs one watch for each directory and no file descriptor.
func watchCost(string) int { return 1 }

// watchBudget is the limit of the watched directories.
func watchBudget() int { return maxWatch }

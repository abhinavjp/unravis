//go:build !windows

package main

// confirmBox has no box off Windows: nothing is ever allowed there.
func confirmBox(string, string) bool { return false }

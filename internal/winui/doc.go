// Package winui is SpoolUp's window on the PC: a native Win32 window that
// SpoolUp draws itself, with no browser engine behind it. It shows what the
// core's app.Control reports (the link to devices and Star Citizen, setup,
// pairing, devices, lights, settings) and calls the same methods the Bridge
// page's routes do, in-process.
//
// Shapes, gradients and icons go through GDI+ (anti-aliased), text through
// GDI with ClearType and the Saira fonts the executable carries
// (assets/fonts), into a memory bitmap copied to the screen in one go. The
// window is per-monitor DPI aware: every size is in DIPs and scaled. It
// repaints only the widgets whose look changed, and has no timers while
// nothing moves, so it sits beside the game at no cost.
//
// Everything is syscall into user32, gdi32, gdiplus and dwmapi: the
// standard library only. Off Windows the package compiles to a stub.
package winui

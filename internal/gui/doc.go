// Package gui provides the native desktop UI for Play2P, built with Fyne
// (pure Go widgets, no webview/browser engine).
//
// It drives the facade.Engine in-process — the same engine the headless CLI
// uses — so there is no separate daemon process and no state drift: every
// view renders from a single live subscription to engine.Subscribe().
package gui

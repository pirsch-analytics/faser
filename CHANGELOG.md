# Changelog

## 1.9.0

* fixed loading favicons from websites that redirect to another host or use relative links
* fixed race condition in cache
* fixed path traversal for the `url` and `fallback` parameters
* added SSRF protection (private and reserved IPs are no longer requested)
* added request timeouts, size limits and a User-Agent for outgoing requests
* added content type detection for downloaded icons
* the unscaled icon is now served if scaling fails
* failed lookups are now only cached for one hour, and fallback icons for one hour in the browser
* the default write timeout is now 15 seconds
* upgraded to Go version 1.27.5
* updated dependencies

## 1.8.0

* upgraded to Go version 1.27
* updated dependencies

## 1.7.0

* upgraded to Go version 1.24
* updated dependencies

## 1.6.1

* improved logging
* updated dependencies

## 1.6.0

* refactored project
* added Makefile
* added vendor directory
* updated dependencies
* upgraded to Go 1.22

## 1.5.0

* switched to Chi router
* improved CORS settings
* only allow GET requests
* updated dependencies
* upgraded to Go 1.20

## 1.4.0

* updated dependencies

## 1.3.0

* respond with default icon to "bad" requests (like keywords instead of a valid URL)

## 1.2.1

* use caching headers to serve icons
* opt out of Google's FLoC
* updated dependencies

## 1.2.0

* select a specific default icon (new optional `fallback` parameter)
* updated dependencies

## 1.1.0

* removed deprecated package io/ioutil, the minimum Go version is now 1.16

## 1.0.1

* fixed selecting largest icon
* fixed fallback to /favicon.ico if index cannot be loaded
* fixed grouping sizes

## 1.0.0

Initial release.

// Command ads-api serves the HTTP API of the classified ads service: it reads its configuration from the environment,
// wires the layers together (DAO, use cases, HTTP) and runs until it is asked to stop.
package main

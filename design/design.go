package design

import . "goa.design/goa/v3/dsl"

var _ = API("account", func() {
	Title("XFSC Account Service")
	Server("account", func() { Services("accounts"); Host("local", func() { URI("http://localhost:8080") }) })
})
var Settings = Type("Settings", func() {
	Attribute("language", String, func() { Enum("de", "en") })
	Attribute("historyLimit", Int, func() { Minimum(1); Maximum(1000) })
	Required("language", "historyLimit")
})
var Account = Type("Account", func() {
	Attribute("id", String)
	Attribute("firstName", String)
	Attribute("lastName", String)
	Attribute("email", String)
	Required("id", "firstName", "lastName", "email")
})
var History = Type("HistoryEntry", func() {
	Attribute("id", String)
	Attribute("type", String)
	Attribute("event", String)
	Attribute("timestamp", String)
	Required("id", "type", "event", "timestamp")
})

func identity() { Attribute("accountID", String, func() { MinLength(1) }); Required("accountID") }
func transport() {
	Header("accountID:X-Account-ID")
	Response(StatusOK)
	Response("not_found", StatusNotFound)
	Response("internal", StatusInternalServerError)
}

var _ = Service("accounts", func() {
	Error("not_found")
	Error("internal")
	Method("profile", func() {
		Payload(func() { identity() })
		Result(Account)
		HTTP(func() { GET("/api/account"); transport() })
	})
	Method("getSettings", func() {
		Payload(func() { identity() })
		Result(Settings)
		HTTP(func() { GET("/api/configuration/user"); transport() })
	})
	Method("language", func() {
		Payload(func() { identity(); Attribute("language", String, func() { Enum("de", "en") }); Required("language") })
		Result(Settings)
		HTTP(func() { PUT("/api/configuration/language"); transport() })
	})
	Method("updateSettings", func() {
		Payload(func() {
			identity()
			Attribute("language", String, func() { Enum("de", "en") })
			Attribute("historyLimit", Int, func() { Minimum(1); Maximum(1000) })
			Required("language", "historyLimit")
		})
		Result(Settings)
		HTTP(func() { PUT("/api/configuration/user"); transport() })
	})
	Method("historyEndpoint", func() {
		Payload(func() { identity() })
		Result(ArrayOf(History))
		HTTP(func() { GET("/api/history"); transport() })
	})
})

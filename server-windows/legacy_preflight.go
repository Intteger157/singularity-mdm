package main

import (
	"encoding/xml"
	"errors"
	"io"
	"os"
)

func checkLegacyTomcatAuth(filename string) error {
	contextFile, err := os.Open(filename)
	if err != nil {
		return errors.New("cannot open the deployed Tomcat context")
	}
	defer contextFile.Close()
	const maxContextBytes = 1 << 20
	content, err := io.ReadAll(io.LimitReader(contextFile, maxContextBytes+1))
	if err != nil || len(content) > maxContextBytes {
		return errors.New("cannot read the deployed Tomcat context within the size limit")
	}
	var config struct {
		XMLName    xml.Name `xml:"Context"`
		Parameters []struct {
			Name  string `xml:"name,attr"`
			Value string `xml:"value,attr"`
		} `xml:"Parameter"`
	}
	if err := xml.Unmarshal(content, &config); err != nil {
		return errors.New("cannot parse the deployed Tomcat context")
	}
	var foundAuth bool
	for _, parameter := range config.Parameters {
		if parameter.Name != "auth.class" {
			continue
		}
		if foundAuth || parameter.Value != "Local" {
			return errors.New("Tomcat auth.class requires review before switching to Go; only the Local provider is supported")
		}
		foundAuth = true
	}
	return nil
}

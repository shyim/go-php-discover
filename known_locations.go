package phpdiscover

// knownLocationGlobs are well-known PHP binary locations used by hosting
// providers (Plesk, cPanel/alt-php, phpbrew, phpfarm, MAMP, ...).
//
// The {major}, {minor}, {release} and {extra} placeholders have been turned
// into glob character classes, so that every installed version is matched
// instead of just the version PHP is currently running under.
func knownLocationGlobs() []string {
	return []string{
		"/opt/plesk/php/[0-9].[0-9]/bin/php",
		"/bin/php[0-9][0-9]",
		"/opt/RZphp[0-9][0-9]/bin/php-cli",
		"/opt/alt/php[0-9][0-9]/usr/bin/php",
		"/opt/php-[0-9].[0-9].[0-9]*/bin/php",
		"/opt/php-[0-9].[0-9]/bin/php",
		"/opt/php[0-9].[0-9]/bin/php",
		"/opt/php[0-9][0-9]/bin/php",
		"/opt/php[0-9]/bin/php",
		"/usr/bin/php[0-9].[0-9]-cli",
		"/usr/bin/php[0-9].[0-9]",
		"/usr/bin/php[0-9][0-9]",
		"/usr/bin/php[0-9][0-9]/php[0-9]",
		"/usr/bin/php[0-9]",
		"/usr/iports/php[0-9][0-9]/bin/php",
		"/usr/lib/cgi-bin/php[0-9].[0-9]",
		"/usr/lib64/php[0-9].[0-9]/bin/php",
		"/usr/local/bin/edis-php-cli-[0-9][0-9]-stable-openssl",
		"/usr/local/bin/edis-php-cli-[0-9][0-9]",
		"/usr/local/bin/php[0-9]-[0-9][0-9]LATEST-CLI",
		"/usr/local/bin/php[0-9].[0-9].[0-9]*-cli",
		"/usr/local/php-[0-9].[0-9]/bin/php",
		"/usr/local/php[0-9][0-9]/bin/php",
		"/usr/local/php[0-9].[0-9]/bin/php",
		"/usr/local/phpfarm/inst/php-[0-9].[0-9]/bin/php",
		"/opt/phpbrew/php/php-[0-9].[0-9]/bin/php",
		"/opt/phpfarm/inst/php-[0-9].[0-9]/bin/php",
		"/vrmd/webserver/php[0-9][0-9]/bin/php",
		"/package/host/localhost/php-[0-9].[0-9]/bin/php",
		"/Applications/MAMP/bin/php/php[0-9].[0-9].[0-9]*/bin/php",
		"/usr/local/bin/php_cli",
		"/usr/local/bin/php",
		"/usr/bin/php",
	}
}

// discoverKnownLocations registers candidates for every known location that
// exists on this machine.
func (d *discoverer) discoverKnownLocations() {
	for _, pattern := range knownLocationGlobs() {
		d.addGlob(pattern, SourceKnownLocation)
	}
}

$ORIGIN snonux.foo.
$TTL 4h
@        IN  SOA  fishfinger.buetow.org. hostmaster.buetow.org. (
                  @SERIAL@   ; serial
                  1h              ; refresh
                  30m             ; retry
                  7d              ; expire
                  1h )            ; negative
         IN NS   fishfinger.buetow.org.
         IN NS   blowfish.buetow.org.

         IN MX 10 fishfinger.buetow.org.
         IN MX 20 blowfish.buetow.org.

        300 IN A @MASTER_IPV4@ ; Enable failover
        300 IN AAAA @MASTER_IPV6@ ; Enable failover
www     300 IN A @MASTER_IPV4@ ; Enable failover
www     300 IN AAAA @MASTER_IPV6@ ; Enable failover
standby  300 IN A @STANDBY_IPV4@ ; Enable failover
standby  300 IN AAAA @STANDBY_IPV6@ ; Enable failover

; Former Bluesky handle @snonux.foo (now @buetow.org, 2026-12-04); remove once the switch is done.
_atproto 300 IN TXT "did=did:plc:ldmzuwvswsezhwlhytmhtxf2"

; Gunrunners game page, served by GitHub Pages (snonux/gunrunners, main:/docs).
gunrunners 3600 IN CNAME snonux.github.io.

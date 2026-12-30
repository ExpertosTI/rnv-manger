#!/bin/bash
MAIL_IP=179.236.65.10
iptables -t nat -C OUTPUT -p tcp -d $MAIL_IP --dport 465 -j DNAT --to-destination ${MAIL_IP}:56900 2>/dev/null || \
  iptables -t nat -A OUTPUT -p tcp -d $MAIL_IP --dport 465 -j DNAT --to-destination ${MAIL_IP}:56900
iptables -t nat -C PREROUTING -p tcp -d $MAIL_IP --dport 465 -j DNAT --to-destination ${MAIL_IP}:56900 2>/dev/null || \
  iptables -t nat -A PREROUTING -p tcp -d $MAIL_IP --dport 465 -j DNAT --to-destination ${MAIL_IP}:56900

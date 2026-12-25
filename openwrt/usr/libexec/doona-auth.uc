'use strict';
import { connect } from 'ubus';
import { stdin } from 'fs';

const sid = trim(stdin.read('line'));
const bus = connect();
const principal = bus.call('session', 'get', { ubus_rpc_session: sid, keys: ['username'] });
if (principal?.values?.username != 'root')
    exit(1);
const acl = bus.call('session', 'access', {
    ubus_rpc_session: sid, scope: 'uci', object: 'honk', function: 'write'
});
exit(acl?.access ? 0 : 1);

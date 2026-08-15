#!/bin/bash
cd ./web && docker build . -t hub.xdocker.ir/xooshe/biblique-web:stable && docker push hub.xdocker.ir/xooshe/biblique-web:stable && cd ../api && docker build . -t hub.xdocker.ir/xooshe/biblique-api:stable && docker push hub.xdocker.ir/xooshe/biblique-api:stable

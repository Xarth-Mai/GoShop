package main

import (
	"fmt"
	"log"

	"github.com/nats-io/nats.go"
)

func main() {
	nc, err := nats.Connect("nats://127.0.0.1:4222")
	if err != nil {
		log.Fatalf("connect error: %v", err)
	}
	defer nc.Close()

	js, err := nc.JetStream()
	if err != nil {
		log.Fatalf("jetstream error: %v", err)
	}

	// 1. 获取 stream 列表
	var streamNames []string
	for s := range js.StreamNames() {
		streamNames = append(streamNames, s)
	}
	fmt.Println("Streams:", streamNames)

	// 2. 获取 GOSHOP_EVENTS stream 详情
	info, err := js.StreamInfo("GOSHOP_EVENTS")
	if err != nil {
		log.Printf("stream info error: %v", err)
	} else {
		fmt.Printf("Stream Info for GOSHOP_EVENTS:\n")
		fmt.Printf(" - State.Msgs: %d\n", info.State.Msgs)
		fmt.Printf(" - State.Bytes: %d\n", info.State.Bytes)
		fmt.Printf(" - Config.Subjects: %v\n", info.Config.Subjects)
	}

	// 3. 获取 GOSHOP_EVENTS 下的所有 consumers
	var consumers []string
	for c := range js.ConsumerNames("GOSHOP_EVENTS") {
		consumers = append(consumers, c)
	}
	fmt.Println("Consumers:", consumers)
	for _, c := range consumers {
		cinfo, err := js.ConsumerInfo("GOSHOP_EVENTS", c)
		if err == nil {
			fmt.Printf("Consumer: %s\n", c)
			fmt.Printf(" - Delivered: Sent seq %d, Ack seq %d\n", cinfo.Delivered.Stream, cinfo.AckFloor.Stream)
			fmt.Printf(" - NumPending: %d\n", cinfo.NumPending)
			fmt.Printf(" - NumAckPending: %d\n", cinfo.NumAckPending)
		} else {
			log.Printf(" - consumer info error for %s: %v\n", c, err)
		}
	}
}

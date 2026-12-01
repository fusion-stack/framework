<?php

declare(strict_types=1);

namespace App\Mail;

use App\Models\Order;
use Illuminate\Mail\Mailable;
use Illuminate\Mail\Mailables\Content;
use Illuminate\Mail\Mailables\Envelope;

final class InvoiceMail extends Mailable
{
    public function __construct(public readonly Order $order, public readonly ?string $note = null) {}

    public function envelope(): Envelope
    {
        return new Envelope(subject: "Invoice for order {$this->order->id}");
    }

    public function content(): Content
    {
        $total = number_format($this->order->total_cents / 100, 2).' '.$this->order->currency;

        return new Content(htmlString: '<p>'.e($this->note ?? 'Thank you for your order.').'</p>'
            .'<p>Order '.$this->order->id.': '.e($total).', '.e($this->order->status).'.</p>');
    }
}
